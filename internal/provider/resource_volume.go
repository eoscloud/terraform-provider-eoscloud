package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &volumeResource{}
var _ resource.ResourceWithImportState = &volumeResource{}

type volumeResource struct {
	client sdk.Client
}

type volumeResourceModel struct {
	ID          types.String `tfsdk:"id"`
	BlockID     types.String `tfsdk:"block_id"`
	Name        types.String `tfsdk:"name"`
	Label       types.String `tfsdk:"label"`
	Description types.String `tfsdk:"description"`
	Capacity    types.Int64  `tfsdk:"capacity"`
	RootDisk    types.Bool   `tfsdk:"root_disk"`
	StorageType types.String `tfsdk:"storage_type"`
	Status      types.String `tfsdk:"status"`
	VMID        types.String `tfsdk:"vm_id"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewVolumeResource() resource.Resource {
	return &volumeResource{}
}

func (r *volumeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume"
}

func (r *volumeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud volume.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"block_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the block where the volume is created.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
			},
			"label": schema.StringAttribute{
				Computed:    true,
				Description: "Label of the volume, used as the serial of the block device when attached to a VM.",
			},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"capacity": schema.Int64Attribute{
				Required:    true,
				Description: "Volume capacity in MB.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplaceIf(
						capacityShrinkRequiresReplace,
						"Volume replacement is required when capacity is decreased.",
						"Volume replacement is required when capacity is decreased.",
					),
				},
			},
			"storage_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Storage type of the volume (standard, local). Defaults to the API default when unset.",
				Validators: []validator.String{
					stringvalidator.OneOf(
						string(model.StorageTypeStandard),
						string(model.StorageTypeLocal),
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"root_disk": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether this volume is a root disk.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"vm_id": schema.StringAttribute{
				Computed:    true,
				Description: "ID of the VM this volume is attached to (if any).",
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

// capacityShrinkRequiresReplace is an Int64RequiresReplaceIfFunc that triggers
// replacement when the planned capacity is less than the current state capacity.
// Capacity can only grow in-place via Grow; shrinking requires destroy+recreate.
func capacityShrinkRequiresReplace(_ context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	if req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if req.PlanValue.ValueInt64() < req.StateValue.ValueInt64() {
		resp.RequiresReplace = true
		resp.Diagnostics.AddAttributeWarning(
			req.Path,
			"capacity shrink requires replacement",
			"Reducing volume capacity requires the resource to be destroyed and recreated.",
		)
	}
}

func (r *volumeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *volumeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan volumeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vol, err := r.client.Volume().Create(ctx, &model.VolumeRequest{
		Block:       plan.BlockID.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Capacity:    int(plan.Capacity.ValueInt64()),
		StorageType: model.StorageTypeEnum(plan.StorageType.ValueString()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating volume", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, vol.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, vol.ID, func(ctx context.Context, id string) (string, bool, error) {
		v, e := r.client.Volume().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if v == nil {
			return "", false, nil
		}
		return string(v.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for volume to be ready", err.Error())
		return
	}

	vol2, err := r.client.Volume().Get(ctx, vol.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading volume after creation", err.Error())
		return
	}

	volumeToModel(vol2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *volumeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state volumeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vol, err := r.client.Volume().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading volume", err.Error())
		return
	}
	if vol == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	volumeToModel(vol, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

//nolint:gocognit // existing complexity, also flagged by SonarQube (go:S3776); refactor separately
func (r *volumeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan volumeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state volumeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// PatchedVolumeRequest no longer carries a size/capacity field — the API
	// removed it and rejects any such field with fieldNotAllowed.
	vol, err := r.client.Volume().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedVolumeRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating volume", err.Error())
		return
	}

	err = waitForStatus(ctx, vol.ID, func(ctx context.Context, id string) (string, bool, error) {
		v, e := r.client.Volume().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if v == nil {
			return "", false, nil
		}
		return string(v.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for volume update", err.Error())
		return
	}

	// If capacity increased, grow the volume in-place via the dedicated action.
	// Capacity decreases are blocked at plan time (RequiresReplace), so we only
	// need to handle the increase case here.
	if plan.Capacity.ValueInt64() > state.Capacity.ValueInt64() {
		idStr := state.ID.ValueString()
		idPtr := &idStr
		_, err = r.client.Volume().Grow(ctx, idPtr, &model.GrowVolumeRequest{
			Capacity: int(plan.Capacity.ValueInt64()),
		})
		if err != nil {
			resp.Diagnostics.AddError("Error growing volume", err.Error())
			return
		}

		err = waitForStatus(ctx, state.ID.ValueString(), func(ctx context.Context, id string) (string, bool, error) {
			v, e := r.client.Volume().Get(ctx, id, nil)
			if e != nil {
				return "", false, e
			}
			if v == nil {
				return "", false, nil
			}
			return string(v.Status), true, nil
		}, string(model.StatusReady))
		if err != nil {
			resp.Diagnostics.AddError("Error waiting for volume grow", err.Error())
			return
		}
	}

	vol2, err := r.client.Volume().Get(ctx, vol.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading volume after update", err.Error())
		return
	}

	volumeToModel(vol2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *volumeResource) statusGetter(ctx context.Context, id string) (string, bool, error) {
	v, e := r.client.Volume().Get(ctx, id, nil)
	return waitGetterResult(v, e, func(v *model.VolumeDetail) string { return string(v.Status) })
}

func (r *volumeResource) attachedGetter(ctx context.Context, id string) (string, bool, error) {
	v, e := r.client.Volume().Get(ctx, id, nil)
	return waitGetterResult(v, e, func(v *model.VolumeDetail) string {
		if v.VM != nil {
			return "attached"
		}
		return string(v.Status)
	})
}

func (r *volumeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state volumeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	vol, err := r.client.Volume().Get(ctx, id, nil)
	if err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error reading volume", err.Error())
		return
	}
	if vol == nil {
		return
	}

	if vol.VM != nil {
		if _, err := r.client.Volume().Detach(ctx, &id); err != nil {
			resp.Diagnostics.AddError("Error detaching volume", err.Error())
			return
		}
		if err := waitForStatus(ctx, id, r.attachedGetter, string(model.StatusReady)); err != nil {
			resp.Diagnostics.AddError("Error waiting for volume to detach", err.Error())
			return
		}
	}

	resp.Diagnostics.Append(deleteAndWait(ctx, id, "volume", r.client.Volume().Delete, r.statusGetter)...)
}

func (r *volumeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func volumeToModel(v *model.VolumeDetail, m *volumeResourceModel) {
	m.ID = types.StringValue(v.ID)
	m.BlockID = types.StringValue(v.Block)
	m.Name = types.StringValue(v.Name)
	m.Label = types.StringValue(v.Label)
	m.Description = types.StringValue(v.Description)
	m.Capacity = types.Int64Value(int64(v.Capacity))
	m.RootDisk = types.BoolValue(v.RootDisk)
	m.StorageType = types.StringValue(string(v.StorageType))
	m.Status = types.StringValue(string(v.Status))
	if v.VM != nil {
		m.VMID = types.StringValue(*v.VM)
	} else {
		m.VMID = types.StringNull()
	}
	m.CreatedAt = types.StringValue(v.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(v.UpdatedAt.Format(time.RFC3339))
}
