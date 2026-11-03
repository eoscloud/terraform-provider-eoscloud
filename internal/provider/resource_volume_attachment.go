package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &volumeAttachmentResource{}

type volumeAttachmentResource struct {
	client sdk.Client
}

type volumeAttachmentResourceModel struct {
	VolumeID types.String `tfsdk:"volume_id"`
	VMID     types.String `tfsdk:"vm_id"`
}

func NewVolumeAttachmentResource() resource.Resource {
	return &volumeAttachmentResource{}
}

func (r *volumeAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume_attachment"
}

func (r *volumeAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches an eos cloud volume to a VM.",
		Attributes: map[string]schema.Attribute{
			"volume_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the volume to attach.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vm_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the VM to attach the volume to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *volumeAttachmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *volumeAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan volumeAttachmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vmID := plan.VMID.ValueString()
	volID := plan.VolumeID.ValueString()
	var vol *model.VolumeDetail
	err := retryOnTransientVMNotReady(ctx, func(ctx context.Context) error {
		v, e := r.client.Volume().Attach(ctx, &volID, &model.VolumeAttachRequest{
			VM: vmID,
		})
		if e != nil {
			return e
		}
		vol = v
		return nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Error attaching volume", err.Error())
		return
	}

	// The plan holds only configured values, so it is already a valid state.
	// Save it before waiting so a failure leaves a tainted resource.
	resp.Diagnostics.Append(savePartialStateWithoutID(req.Plan, &resp.State)...)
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
		resp.Diagnostics.AddError("Error waiting for volume attachment", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *volumeAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state volumeAttachmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	vol, err := r.client.Volume().Get(ctx, state.VolumeID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading volume attachment", err.Error())
		return
	}
	if vol == nil || vol.VM == nil || *vol.VM != state.VMID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *volumeAttachmentResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Update not supported", "Volume attachments must be replaced, not updated.")
}

func (r *volumeAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state volumeAttachmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	volID := state.VolumeID.ValueString()
	err := retryOnTransientVMNotReady(ctx, func(ctx context.Context) error {
		_, e := r.client.Volume().Detach(ctx, &volID)
		return e
	})
	if err != nil {
		resp.Diagnostics.AddError("Error detaching volume", err.Error())
		return
	}

	err = waitForStatus(ctx, volID, func(ctx context.Context, id string) (string, bool, error) {
		v, e := r.client.Volume().Get(ctx, id, nil)
		return waitGetterResult(v, e, func(v *model.VolumeDetail) string { return string(v.Status) })
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for volume to be ready after detach", err.Error())
	}
}
