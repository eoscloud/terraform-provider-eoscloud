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

var _ resource.Resource = &peeringGroupResource{}
var _ resource.ResourceWithImportState = &peeringGroupResource{}

type peeringGroupResource struct {
	client sdk.Client
}

type peeringGroupResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	DistrictID  types.String `tfsdk:"district_id"`
	NetworkIds  types.Set    `tfsdk:"network_ids"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewPeeringGroupResource() resource.Resource {
	return &peeringGroupResource{}
}

func (r *peeringGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_peering_group"
}

func (r *peeringGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud peering group.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the peering group.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the peering group.",
			},
			"district_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the district the peering group belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			// A set, because the API returns members in no particular order.
			"network_ids": schema.SetAttribute{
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

func (r *peeringGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *peeringGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan peeringGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	networkIDs, diags := setToStrings(ctx, plan.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.PeeringGroups().Create(ctx, &model.PeeringGroupRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
		DistrictID:  plan.DistrictID.ValueString(),
		NetworkIds:  networkIDs,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating peering group", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, grp.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.waitPeeringGroupReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for peering group to be ready", err.Error())
		return
	}

	grp2, err := r.client.PeeringGroups().Get(ctx, grp.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading peering group after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(peeringGroupToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *peeringGroupResource) waitPeeringGroupReady(ctx context.Context, id string) error {
	return waitForStatus(ctx, id, func(ctx context.Context, id string) (string, bool, error) {
		g, e := r.client.PeeringGroups().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if g == nil {
			return "", false, nil
		}
		return string(g.Status), true, nil
	}, string(model.StatusReady))
}

func (r *peeringGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state peeringGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.PeeringGroups().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading peering group", err.Error())
		return
	}
	if grp == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(peeringGroupToModel(ctx, grp, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *peeringGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan peeringGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state peeringGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planNetworkIDs, diags := setToStrings(ctx, plan.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	stateNetworkIDs, diags := setToStrings(ctx, state.NetworkIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	grp, err := r.client.PeeringGroups().UpdatePartial(ctx, id, &model.PatchedPeeringGroupRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating peering group", err.Error())
		return
	}

	if err := r.waitPeeringGroupReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for peering group update", err.Error())
		return
	}

	toRemove, toAdd := diffStringSlices(stateNetworkIDs, planNetworkIDs)

	if summary, err := r.syncMembers(ctx, id, toRemove, toAdd); err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}

	grp2, err := r.client.PeeringGroups().Get(ctx, id, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading peering group after update", err.Error())
		return
	}

	resp.Diagnostics.Append(peeringGroupToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// syncMembers removes and adds the given networks one at a time, waiting for the
// peering to become ready after each change. On failure it returns the error
// summary to report together with the error.
func (r *peeringGroupResource) syncMembers(ctx context.Context, id string, toRemove, toAdd []string) (string, error) {
	for _, networkID := range toRemove {
		if _, err := r.client.PeeringGroups().RemoveMember(ctx, &id, &model.PeeringGroupMemberRequest{Network: networkID}); err != nil {
			return "Error removing network from peering group", err
		}
		if err := r.waitPeeringGroupReady(ctx, id); err != nil {
			return "Error waiting for peering group update", err
		}
	}

	for _, networkID := range toAdd {
		if _, err := r.client.PeeringGroups().AddMember(ctx, &id, &model.PeeringGroupMemberRequest{Network: networkID}); err != nil {
			return "Error adding network to peering group", err
		}
		if err := r.waitPeeringGroupReady(ctx, id); err != nil {
			return "Error waiting for peering group update", err
		}
	}

	return "", nil
}

func (r *peeringGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state peeringGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	// The API refuses to delete a group that still has members, so remove
	// them first. Use the live member list, not state, to also catch members
	// added outside Terraform.
	grp, err := r.client.PeeringGroups().Get(ctx, id, nil)
	if err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error reading peering group before deletion", err.Error())
		return
	}
	if grp == nil {
		return
	}
	if summary, err := r.syncMembers(ctx, id, grp.NetworkIds, nil); err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}

	resp.Diagnostics.Append(deleteAndWait(
		ctx,
		id,
		"peering group",
		r.client.PeeringGroups().Delete,
		r.statusGetter,
	)...)
}

func (r *peeringGroupResource) statusGetter(ctx context.Context, id string) (string, bool, error) {
	g, e := r.client.PeeringGroups().Get(ctx, id, nil)
	return waitGetterResult(g, e, func(g *model.PeeringGroup) string { return string(g.Status) })
}

func (r *peeringGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func peeringGroupToModel(ctx context.Context, g *model.PeeringGroup, m *peeringGroupResourceModel) diag.Diagnostics {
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

	networkIDs, d := stringsToSet(ctx, g.NetworkIds)
	diags.Append(d...)
	m.NetworkIds = networkIDs

	return diags
}
