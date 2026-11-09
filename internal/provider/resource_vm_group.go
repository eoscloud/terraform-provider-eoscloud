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

var _ resource.Resource = &vmGroupResource{}
var _ resource.ResourceWithImportState = &vmGroupResource{}

type vmGroupResource struct {
	client sdk.Client
}

type vmGroupResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	DistrictID  types.String `tfsdk:"district_id"`
	VMIds       types.List   `tfsdk:"vm_ids"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewVMGroupResource() resource.Resource {
	return &vmGroupResource{}
}

func (r *vmGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_group"
}

func (r *vmGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud VM group.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the VM group.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the VM group.",
			},
			"district_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the district the VM group belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vm_ids": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "IDs of the VMs that belong to this group.",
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

func (r *vmGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *vmGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vmGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vmIDs, diags := listToStrings(ctx, plan.VMIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.VMGroups().Create(ctx, &model.VMGroupRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
		DistrictID:  plan.DistrictID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating VM group", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, grp.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.waitVMGroupReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for VM group to be ready", err.Error())
		return
	}

	for _, vmID := range vmIDs {
		if _, err := r.client.VMGroups().AddMember(ctx, &grp.ID, &model.VMGroupMemberRequest{VM: vmID}); err != nil {
			resp.Diagnostics.AddError("Error adding VM to VM group", err.Error())
			return
		}
		if err := r.waitVMGroupReady(ctx, grp.ID); err != nil {
			resp.Diagnostics.AddError("Error waiting for VM group to be ready", err.Error())
			return
		}
	}

	grp2, err := r.client.VMGroups().Get(ctx, grp.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading VM group after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(vmGroupToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// waitVMGroupReady blocks until the VM group identified by id reaches the ready status.
func (r *vmGroupResource) waitVMGroupReady(ctx context.Context, id string) error {
	return waitForStatus(ctx, id, func(ctx context.Context, id string) (string, bool, error) {
		g, e := r.client.VMGroups().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if g == nil {
			return "", false, nil
		}
		return string(g.Status), true, nil
	}, string(model.StatusReady))
}

func (r *vmGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vmGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	grp, err := r.client.VMGroups().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading VM group", err.Error())
		return
	}
	if grp == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(vmGroupToModel(ctx, grp, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

//nolint:gocognit // existing complexity, also flagged by SonarQube (go:S3776); refactor separately
func (r *vmGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vmGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state vmGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planVMIDs, diags := listToStrings(ctx, plan.VMIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	stateVMIDs, diags := listToStrings(ctx, state.VMIds)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	grp, err := r.client.VMGroups().UpdatePartial(ctx, id, &model.PatchedVMGroupRequest{
		Name:        plan.Name.ValueString(),
		Description: optionalStringPtr(plan.Description),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating VM group", err.Error())
		return
	}

	if err := r.waitVMGroupReady(ctx, grp.ID); err != nil {
		resp.Diagnostics.AddError("Error waiting for VM group update", err.Error())
		return
	}

	toRemove, toAdd := diffStringSlices(stateVMIDs, planVMIDs)

	for _, vmID := range toRemove {
		if _, err := r.client.VMGroups().RemoveMember(ctx, &id, &model.VMGroupMemberRequest{VM: vmID}); err != nil {
			resp.Diagnostics.AddError("Error removing VM from VM group", err.Error())
			return
		}
		if err := r.waitVMGroupReady(ctx, id); err != nil {
			resp.Diagnostics.AddError("Error waiting for VM group update", err.Error())
			return
		}
	}

	for _, vmID := range toAdd {
		if _, err := r.client.VMGroups().AddMember(ctx, &id, &model.VMGroupMemberRequest{VM: vmID}); err != nil {
			resp.Diagnostics.AddError("Error adding VM to VM group", err.Error())
			return
		}
		if err := r.waitVMGroupReady(ctx, id); err != nil {
			resp.Diagnostics.AddError("Error waiting for VM group update", err.Error())
			return
		}
	}

	grp2, err := r.client.VMGroups().Get(ctx, id, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading VM group after update", err.Error())
		return
	}

	resp.Diagnostics.Append(vmGroupToModel(ctx, grp2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// diffStringSlices returns the elements of `from` not present in `to` (removed)
// and the elements of `to` not present in `from` (added).
func diffStringSlices(from, to []string) (removed, added []string) {
	fromSet := make(map[string]struct{}, len(from))
	for _, s := range from {
		fromSet[s] = struct{}{}
	}
	toSet := make(map[string]struct{}, len(to))
	for _, s := range to {
		toSet[s] = struct{}{}
	}

	for _, s := range from {
		if _, ok := toSet[s]; !ok {
			removed = append(removed, s)
		}
	}
	for _, s := range to {
		if _, ok := fromSet[s]; !ok {
			added = append(added, s)
		}
	}
	return removed, added
}

func (r *vmGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vmGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.client.VMGroups().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting VM group", err.Error())
		return
	}

	getter := func(ctx context.Context, id string) (string, bool, error) {
		g, e := r.client.VMGroups().Get(ctx, id, nil)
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
		resp.Diagnostics.AddError("Error waiting for VM group to be deleted", err.Error())
	}
}

func (r *vmGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// optionalStringPtr returns nil for a null/unknown value, else a pointer to it.
func optionalStringPtr(s types.String) *string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	v := s.ValueString()
	return &v
}

func vmGroupToModel(ctx context.Context, g *model.VMGroup, m *vmGroupResourceModel) diag.Diagnostics {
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

	// The API does not guarantee member order; keep the order from the plan/state
	// so Terraform does not see an inconsistent result after apply.
	prior, d := listToStrings(ctx, m.VMIds)
	diags.Append(d...)
	vmIDs, d := stringsToList(ctx, orderLike(prior, g.VMIds))
	diags.Append(d...)
	m.VMIds = vmIDs

	return diags
}

// orderLike returns the elements of actual ordered by their position in prior.
// Elements not in prior are appended in their original order; elements of prior
// missing from actual are dropped.
func orderLike(prior, actual []string) []string {
	remaining := make(map[string]int, len(actual))
	for _, s := range actual {
		remaining[s]++
	}
	out := make([]string, 0, len(actual))
	for _, s := range prior {
		if remaining[s] > 0 {
			remaining[s]--
			out = append(out, s)
		}
	}
	for _, s := range actual {
		if remaining[s] > 0 {
			remaining[s]--
			out = append(out, s)
		}
	}
	return out
}
