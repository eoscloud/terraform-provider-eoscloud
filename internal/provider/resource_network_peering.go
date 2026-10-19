package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &networkPeeringResource{}
var _ resource.ResourceWithImportState = &networkPeeringResource{}

type networkPeeringResource struct {
	client sdk.Client
}

type networkPeeringResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	DistrictID  types.String `tfsdk:"district_id"`
	NetworkIds  types.List   `tfsdk:"network_ids"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewNetworkPeeringResource() resource.Resource {
	return &networkPeeringResource{}
}

func (r *networkPeeringResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_peering"
}

func (r *networkPeeringResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud network peering.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the network peering.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the network peering.",
			},
			"district_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the district the network peering belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"network_ids": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "IDs of the networks that belong to this group.",
			},
			"status": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (r *networkPeeringResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(sdk.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data", "Expected sdk.Client")
		return
	}
	r.client = client
}

func (r *networkPeeringResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkPeeringResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	networkIDs, diags := listToStrings(ctx, plan.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.NetworkPeerings().Create(ctx, &model.NetworkPeeringRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
		DistrictID:  plan.DistrictID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating network peering", err.Error())
		return
	}

	if err := r.waitNetworkPeeringReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for network peering to be ready", err.Error())
		return
	}

	for _, networkID := range networkIDs {
		if _, err := r.client.NetworkPeerings().AddMember(ctx, &grp.ID, &model.NetworkPeeringMemberRequest{Network: networkID}); err != nil {
			resp.Diagnostics.AddError("Error adding network to network peering", err.Error())
			return
		}
		if err := r.waitNetworkPeeringReady(ctx, grp.ID); err != nil {
			resp.Diagnostics.AddError("Error waiting for network peering to be ready", err.Error())
			return
		}
	}

	grp2, err := r.client.NetworkPeerings().Get(ctx, grp.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading network peering after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(networkPeeringToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkPeeringResource) waitNetworkPeeringReady(ctx context.Context, id string) error {
	return waitForStatus(ctx, id, func(ctx context.Context, id string) (string, bool, error) {
		g, e := r.client.NetworkPeerings().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if g == nil {
			return "", false, nil
		}
		return string(g.Status), true, nil
	}, string(model.StatusReady))
}

func (r *networkPeeringResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state networkPeeringResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.NetworkPeerings().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading network peering", err.Error())
		return
	}
	if grp == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(networkPeeringToModel(ctx, grp, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *networkPeeringResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan networkPeeringResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state networkPeeringResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planNetworkIDs, diags := listToStrings(ctx, plan.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	stateNetworkIDs, diags := listToStrings(ctx, state.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	grp, err := r.client.NetworkPeerings().UpdatePartial(ctx, id, &model.PatchedNetworkPeeringRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating network peering", err.Error())
		return
	}

	if err := r.waitNetworkPeeringReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for network peering update", err.Error())
		return
	}

	toRemove, toAdd := diffStringSlices(stateNetworkIDs, planNetworkIDs)

	if summary, err := r.syncMembers(ctx, id, toRemove, toAdd); err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}

	grp2, err := r.client.NetworkPeerings().Get(ctx, id, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading network peering after update", err.Error())
		return
	}

	resp.Diagnostics.Append(networkPeeringToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// syncMembers removes and adds the given networks one at a time, waiting for the
// peering to become ready after each change. On failure it returns the error
// summary to report together with the error.
func (r *networkPeeringResource) syncMembers(ctx context.Context, id string, toRemove, toAdd []string) (string, error) {
	for _, networkID := range toRemove {
		if _, err := r.client.NetworkPeerings().RemoveMember(ctx, &id, &model.NetworkPeeringMemberRequest{Network: networkID}); err != nil {
			return "Error removing network from network peering", err
		}
		if err := r.waitNetworkPeeringReady(ctx, id); err != nil {
			return "Error waiting for network peering update", err
		}
	}

	for _, networkID := range toAdd {
		if _, err := r.client.NetworkPeerings().AddMember(ctx, &id, &model.NetworkPeeringMemberRequest{Network: networkID}); err != nil {
			return "Error adding network to network peering", err
		}
		if err := r.waitNetworkPeeringReady(ctx, id); err != nil {
			return "Error waiting for network peering update", err
		}
	}

	return "", nil
}

func (r *networkPeeringResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state networkPeeringResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.client.NetworkPeerings().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting network peering", err.Error())
		return
	}

	getter := func(ctx context.Context, id string) (string, bool, error) {
		g, e := r.client.NetworkPeerings().Get(ctx, id, nil)
		if e != nil {
			if isNotFound(e) {
				return "", false, nil
			}
			return "", false, e
		}
		if g == nil {
			return "", false, nil
		}
		return string(g.Status), true, nil
	}
	if err := waitForStatus(ctx, id, getter, "deleted"); err != nil {
		resp.Diagnostics.AddError("Error waiting for network peering to be deleted", err.Error())
	}
}

func (r *networkPeeringResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func networkPeeringToModel(ctx context.Context, g *model.NetworkPeering, m *networkPeeringResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.StringValue(g.ID)
	m.Name = types.StringValue(g.Name)
	if g.Description != nil {
		m.Description = types.StringValue(*g.Description)
	} else {
		m.Description = types.StringNull()
	}
	m.DistrictID = types.StringValue(g.DistrictID)
	m.Status = types.StringValue(string(g.Status))
	m.CreatedAt = types.StringValue(g.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(g.UpdatedAt.Format(time.RFC3339))

	networkIDs, d := stringsToList(ctx, g.NetworkIds)
	diags.Append(d...)
	m.NetworkIds = networkIDs

	return diags
}
