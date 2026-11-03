package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &vmResource{}
var _ resource.ResourceWithImportState = &vmResource{}

type vmResource struct {
	client sdk.Client
}

type vmResourceModel struct {
	ID          types.String `tfsdk:"id"`
	BlockID     types.String `tfsdk:"block_id"`
	ProductID   types.String `tfsdk:"product_id"`
	NetworkID   types.String `tfsdk:"network_id"`
	ImageID     types.String `tfsdk:"image_id"`
	TemplateID  types.String `tfsdk:"template_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	DiskSize    types.Int64  `tfsdk:"disk_size"`
	UserData    types.String `tfsdk:"user_data"`
	IPv4        types.String `tfsdk:"ipv4"`
	IPv6        types.String `tfsdk:"ipv6"`
	Status      types.String `tfsdk:"status"`
	PowerState  types.String `tfsdk:"power_state"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewVMResource() resource.Resource {
	return &vmResource{}
}

func (r *vmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (r *vmResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud Virtual Machine.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"block_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the block (availability zone) where the VM is created.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"product_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the product (size/flavor) for this VM.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"network_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the network to attach the VM to.",
			},
			"image_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "ID of the VM image to boot from. Mutually exclusive with template_id. " +
					"When creating from a template, this is computed from the template's underlying image.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"template_id": schema.StringAttribute{
				Optional:    true,
				Description: "ID of the VM template to create from. Mutually exclusive with image_id.",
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
			"disk_size": schema.Int64Attribute{
				Required:    true,
				Description: "Disk size in MB.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"user_data": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Raw cloud-init user data applied to the VM at first boot. " +
					"The provider base64-encodes it before sending to the API. Only " +
					"consumed at creation; changing it forces the VM to be replaced.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"ipv4": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ipv6": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"power_state": schema.StringAttribute{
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

func (r *vmResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &model.VMRequest{
		Block:       plan.BlockID.ValueString(),
		Product:     plan.ProductID.ValueString(),
		Network:     plan.NetworkID.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		DiskSize:    int(plan.DiskSize.ValueInt64()),
	}
	if !plan.ImageID.IsNull() && !plan.ImageID.IsUnknown() {
		createReq.Image = plan.ImageID.ValueString()
	}
	if !plan.TemplateID.IsNull() && !plan.TemplateID.IsUnknown() {
		createReq.Template = plan.TemplateID.ValueString()
	}
	if !plan.UserData.IsNull() && !plan.UserData.IsUnknown() {
		createReq.UserData = plan.UserData.ValueString()
	}

	vm, err := r.client.VM().Create(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating VM", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, vm.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, vm.ID, func(ctx context.Context, id string) (string, bool, error) {
		v, e := r.client.VM().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if v == nil {
			return "", false, nil
		}
		return string(v.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for VM to be ready", err.Error())
		return
	}

	vm2, err := r.client.VM().Get(ctx, vm.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading VM after creation", err.Error())
		return
	}

	vmToModel(vm2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vm, err := r.client.VM().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading VM", err.Error())
		return
	}
	if vm == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	vmToModel(vm, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vm, err := r.client.VM().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedVMRequest{
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating VM", err.Error())
		return
	}

	err = waitForStatus(ctx, vm.ID, func(ctx context.Context, id string) (string, bool, error) {
		v, e := r.client.VM().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if v == nil {
			return "", false, nil
		}
		return string(v.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for VM update", err.Error())
		return
	}

	vm2, err := r.client.VM().Get(ctx, vm.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading VM after update", err.Error())
		return
	}

	vmToModel(vm2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vmResource) statusGetter(ctx context.Context, id string) (string, bool, error) {
	v, e := r.client.VM().Get(ctx, id, nil)
	return waitGetterResult(v, e, func(v *model.VMDetail) string { return string(v.Status) })
}

func (r *vmResource) powerStateGetter(ctx context.Context, id string) (string, bool, error) {
	v, e := r.client.VM().Get(ctx, id, nil)
	return waitGetterResult(v, e, func(v *model.VMDetail) string { return string(v.PowerState) })
}

func (r *vmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	vm, err := r.client.VM().Get(ctx, id, nil)
	if err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error reading VM", err.Error())
		return
	}
	if vm == nil {
		return
	}

	if vm.PowerState != model.PowerStateStopped {
		if _, err := r.client.VM().ForcePowerOff(ctx, &id, &model.VMPowerActionRequest{}); err != nil {
			resp.Diagnostics.AddError("Error force-stopping VM", err.Error())
			return
		}
		if err := waitForStatus(ctx, id, r.powerStateGetter, string(model.PowerStateStopped)); err != nil {
			resp.Diagnostics.AddError("Error waiting for VM to stop", err.Error())
			return
		}
	}

	resp.Diagnostics.Append(deleteAndWait(ctx, id, "VM", r.client.VM().Delete, r.statusGetter)...)
}

func (r *vmResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func vmToModel(v *model.VMDetail, m *vmResourceModel) {
	m.ID = types.StringValue(v.ID)
	m.BlockID = types.StringValue(v.Block)
	m.ProductID = types.StringValue(v.Product)
	m.NetworkID = types.StringValue(v.Network)
	m.ImageID = types.StringValue(v.Image)
	m.Name = types.StringValue(v.Name)
	m.Description = types.StringValue(v.Description)
	m.DiskSize = types.Int64Value(int64(v.DiskSize))
	m.IPv4 = types.StringValue(v.IPv4)
	m.IPv6 = types.StringValue(v.IPv6)
	m.Status = types.StringValue(string(v.Status))
	m.PowerState = types.StringValue(string(v.PowerState))
	m.CreatedAt = types.StringValue(v.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(v.UpdatedAt.Format(time.RFC3339))
}
