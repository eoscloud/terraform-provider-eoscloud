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

var _ resource.Resource = &publicIPAttachmentResource{}

type publicIPAttachmentResource struct {
	client sdk.Client
}

type publicIPAttachmentResourceModel struct {
	PublicIPID types.String `tfsdk:"public_ip_id"`
	VMID       types.String `tfsdk:"vm_id"`
}

func NewPublicIPAttachmentResource() resource.Resource {
	return &publicIPAttachmentResource{}
}

func (r *publicIPAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_public_ip_attachment"
}

func (r *publicIPAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches an eos cloud public IP to a VM.",
		Attributes: map[string]schema.Attribute{
			"public_ip_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the public IP to attach.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vm_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the VM to attach the public IP to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *publicIPAttachmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *publicIPAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan publicIPAttachmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pipID := plan.PublicIPID.ValueString()
	vmID := plan.VMID.ValueString()
	var pip *model.PublicIP
	err := retryOnTransientVMNotReady(ctx, func(ctx context.Context) error {
		p, e := r.client.PublicIP().Attach(ctx, &pipID, &model.PublicIPAttachRequest{
			VM: vmID,
		})
		if e != nil {
			return e
		}
		pip = p
		return nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Error attaching public IP to VM", err.Error())
		return
	}

	// The plan holds only configured values, so it is already a valid state.
	// Save it before waiting so a failure leaves a tainted resource.
	resp.Diagnostics.Append(savePartialStateWithoutID(req.Plan, &resp.State)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, pip.ID, func(ctx context.Context, id string) (string, bool, error) {
		p, e := r.client.PublicIP().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if p == nil {
			return "", false, nil
		}
		return string(p.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for public IP attachment", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *publicIPAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state publicIPAttachmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pip, err := r.client.PublicIP().Get(ctx, state.PublicIPID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading public IP attachment", err.Error())
		return
	}
	if pip == nil || pip.VM == nil || *pip.VM != state.VMID.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *publicIPAttachmentResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Update not supported", "Public IP attachments must be replaced, not updated.")
}

func (r *publicIPAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state publicIPAttachmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pipID := state.PublicIPID.ValueString()
	err := retryOnTransientVMNotReady(ctx, func(ctx context.Context) error {
		_, e := r.client.PublicIP().Detach(ctx, &pipID)
		return e
	})
	if err != nil {
		resp.Diagnostics.AddError("Error detaching public IP from VM", err.Error())
		return
	}

	err = waitForStatus(ctx, pipID, func(ctx context.Context, id string) (string, bool, error) {
		p, e := r.client.PublicIP().Get(ctx, id, nil)
		return waitGetterResult(p, e, func(p *model.PublicIP) string { return string(p.Status) })
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for public IP to be ready after detach", err.Error())
	}
}
