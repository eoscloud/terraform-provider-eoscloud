package provider

import (
	"context"
	"sort"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &networkResource{}
var _ resource.ResourceWithImportState = &networkResource{}

type networkResource struct {
	client sdk.Client
}

type networkResourceModel struct {
	ID          types.String `tfsdk:"id"`
	BlockID     types.String `tfsdk:"block_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Status      types.String `tfsdk:"status"`
	DNSZone     types.String `tfsdk:"dns_zone"`
	V4Prefix    types.String `tfsdk:"v4_prefix"`
	V6Prefix    types.String `tfsdk:"v6_prefix"`
	ACLIds      types.List   `tfsdk:"acl_ids"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewNetworkResource() resource.Resource {
	return &networkResource{}
}

func (r *networkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (r *networkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud network.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"block_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the block (availability zone) where the network is created.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"status": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"dns_zone": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"v4_prefix": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					cidrValidator(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"v6_prefix": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					cidrValidator(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"acl_ids": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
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

func (r *networkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *networkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	aclIDs, diags := listToStrings(ctx, plan.ACLIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &model.NetworkRequest{
		Block:       plan.BlockID.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		ACLIds:      aclIDs,
	}
	if !plan.V4Prefix.IsNull() && !plan.V4Prefix.IsUnknown() {
		v := plan.V4Prefix.ValueString()
		createReq.V4Prefix = &v
	}
	if !plan.V6Prefix.IsNull() && !plan.V6Prefix.IsUnknown() {
		v := plan.V6Prefix.ValueString()
		createReq.V6Prefix = &v
	}

	network, err := r.client.Network().Create(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating network", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, network.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, network.ID, func(ctx context.Context, id string) (string, bool, error) {
		n, e := r.client.Network().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if n == nil {
			return "", false, nil
		}
		return string(n.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for network to be ready", err.Error())
		return
	}

	network2, err := r.client.Network().Get(ctx, network.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading network after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(networkToModel(ctx, r.client, network2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state networkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	network, err := r.client.Network().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading network", err.Error())
		return
	}
	if network == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(networkToModel(ctx, r.client, network, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *networkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan networkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state networkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	aclIDs, diags := listToStrings(ctx, plan.ACLIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// PatchedNetworkRequest.ACLIds fully replaces the network's attached ACL
	// list. plan.ACLIds never contains the default ACL (Read filters it out
	// of state), so it must be merged back in here or the update would
	// detach it from the network.
	currentNetwork, err := r.client.Network().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading network before update", err.Error())
		return
	}
	defaultIDs, diags := fetchDefaultACLIDs(ctx, r.client, currentNetwork.ACLIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	aclIDSet := map[string]bool{}
	for _, id := range aclIDs {
		aclIDSet[id] = true
	}
	for id := range defaultIDs {
		aclIDSet[id] = true
	}
	mergedACLIDs := make([]string, 0, len(aclIDSet))
	for id := range aclIDSet {
		mergedACLIDs = append(mergedACLIDs, id)
	}
	sort.Strings(mergedACLIDs)

	updateReq := &model.PatchedNetworkRequest{
		Description: plan.Description.ValueString(),
		ACLIds:      mergedACLIDs,
	}

	network, err := r.client.Network().UpdatePartial(ctx, state.ID.ValueString(), updateReq)
	if err != nil {
		resp.Diagnostics.AddError("Error updating network", err.Error())
		return
	}

	err = waitForStatus(ctx, network.ID, func(ctx context.Context, id string) (string, bool, error) {
		n, e := r.client.Network().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if n == nil {
			return "", false, nil
		}
		return string(n.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for network update", err.Error())
		return
	}

	network2, err := r.client.Network().Get(ctx, network.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading network after update", err.Error())
		return
	}

	resp.Diagnostics.Append(networkToModel(ctx, r.client, network2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state networkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.client.Network().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting network", err.Error())
		return
	}

	getter := func(ctx context.Context, id string) (string, bool, error) {
		n, e := r.client.Network().Get(ctx, id, nil)
		if e != nil {
			if isNotFound(e) {
				return "", false, nil
			}
			return "", false, e
		}
		if n == nil {
			return "", false, nil
		}
		return string(n.Status), true, nil
	}
	if err := waitForStatus(ctx, id, getter, "deleted"); err != nil {
		resp.Diagnostics.AddError("Error waiting for network to be deleted", err.Error())
	}
}

func (r *networkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func networkToModel(ctx context.Context, client sdk.Client, n *model.Network, m *networkResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(n.ID)
	m.BlockID = types.StringValue(n.Block)
	m.Name = types.StringValue(n.Name)
	m.Description = types.StringValue(n.Description)
	m.Status = types.StringValue(string(n.Status))
	m.DNSZone = types.StringValue(n.DNSZone)
	if n.V4Prefix != nil {
		m.V4Prefix = types.StringValue(*n.V4Prefix)
	} else {
		m.V4Prefix = types.StringNull()
	}
	if n.V6Prefix != nil {
		m.V6Prefix = types.StringValue(*n.V6Prefix)
	} else {
		m.V6Prefix = types.StringNull()
	}

	// The platform auto-attaches a default ACL to every network. We filter
	// those out before storing acl_ids so they don't cause spurious drift on
	// subsequent plan/apply cycles.
	var filtered []string
	if len(n.ACLIds) > 0 {
		defaultIDs, d := fetchDefaultACLIDs(ctx, client, n.ACLIds)
		diags.Append(d...)
		if diags.HasError() {
			return diags
		}
		for _, id := range n.ACLIds {
			if !defaultIDs[id] {
				filtered = append(filtered, id)
			}
		}
		sort.Strings(filtered)
	}

	aclList, d := stringsToListLike(ctx, m.ACLIds, filtered)
	diags.Append(d...)
	m.ACLIds = aclList
	m.CreatedAt = types.StringValue(n.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(n.UpdatedAt.Format(time.RFC3339))
	return diags
}

// fetchDefaultACLIDs returns the subset of the given ACL IDs that are marked
// as default. It fetches each ACL individually to avoid paginating the full
// block ACL list, which caused HTTP 414 when blocks had many ACLs.
func fetchDefaultACLIDs(ctx context.Context, client sdk.Client, aclIDs []string) (map[string]bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	defaultIDs := map[string]bool{}
	for _, id := range aclIDs {
		acl, err := client.ACL().Get(ctx, id, nil)
		if err != nil {
			diags.AddError("Error fetching ACL", err.Error())
			return nil, diags
		}
		if acl.Default {
			defaultIDs[id] = true
		}
	}
	return defaultIDs, diags
}
