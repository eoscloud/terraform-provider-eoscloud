package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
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

var _ resource.Resource = &publicIPResource{}
var _ resource.ResourceWithImportState = &publicIPResource{}

type publicIPResource struct {
	client sdk.Client
}

type publicIPResourceModel struct {
	ID          types.String `tfsdk:"id"`
	IP          types.String `tfsdk:"ip"`
	IPFamily    types.Int64  `tfsdk:"ip_family"`
	Description types.String `tfsdk:"description"`
	Default     types.Bool   `tfsdk:"default"`
	NetworkID   types.String `tfsdk:"network_id"`
	VMID        types.String `tfsdk:"vm_id"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewPublicIPResource() resource.Resource {
	return &publicIPResource{}
}

func (r *publicIPResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_public_ip"
}

func (r *publicIPResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud public IP address.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ip": schema.StringAttribute{
				Computed:    true,
				Description: "The assigned IP address.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ip_family": schema.Int64Attribute{
				Required:    true,
				Description: "IP address family: 4 for IPv4, 6 for IPv6.",
				Validators: []validator.Int64{
					int64validator.OneOf(4, 6),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the public IP.",
			},
			"default": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether this is the default public IP for the network.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"network_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the network this public IP belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vm_id": schema.StringAttribute{
				Computed:    true,
				Description: "ID of the VM this public IP is attached to (if any).",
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

func (r *publicIPResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *publicIPResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan publicIPResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pip, err := r.client.PublicIP().Create(ctx, &model.PublicIPRequest{
		IPFamily:    model.IpFamilyEnum(plan.IPFamily.ValueInt64()),
		Network:     plan.NetworkID.ValueString(),
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating public IP", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, pip.ID)...)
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
		resp.Diagnostics.AddError("Error waiting for public IP to be ready", err.Error())
		return
	}

	pip2, err := r.client.PublicIP().Get(ctx, pip.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading public IP after creation", err.Error())
		return
	}

	publicIPToModel(pip2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *publicIPResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state publicIPResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pip, err := r.client.PublicIP().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading public IP", err.Error())
		return
	}
	if pip == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	publicIPToModel(pip, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *publicIPResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan publicIPResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state publicIPResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pip, err := r.client.PublicIP().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedPublicIPRequest{
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating public IP", err.Error())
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
		resp.Diagnostics.AddError("Error waiting for public IP update", err.Error())
		return
	}

	pip2, err := r.client.PublicIP().Get(ctx, pip.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading public IP after update", err.Error())
		return
	}

	publicIPToModel(pip2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *publicIPResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state publicIPResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.PublicIP().Delete(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting public IP", err.Error())
	}
}

func (r *publicIPResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func publicIPToModel(p *model.PublicIP, m *publicIPResourceModel) {
	m.ID = types.StringValue(p.ID)
	if p.IP != nil {
		m.IP = types.StringValue(*p.IP)
	} else {
		m.IP = types.StringNull()
	}
	m.IPFamily = types.Int64Value(int64(p.IPFamily))
	m.Description = types.StringValue(p.Description)
	m.Default = types.BoolValue(p.Default)
	m.NetworkID = types.StringValue(p.Network)
	if p.VM != nil {
		m.VMID = types.StringValue(*p.VM)
	} else {
		m.VMID = types.StringNull()
	}
	m.Status = types.StringValue(string(p.Status))
	m.CreatedAt = types.StringValue(p.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(p.UpdatedAt.Format(time.RFC3339))
}
