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
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &portForwardResource{}
var _ resource.ResourceWithImportState = &portForwardResource{}

type portForwardResource struct {
	client sdk.Client
}

type portForwardResourceModel struct {
	ID               types.String `tfsdk:"id"`
	NetworkID        types.String `tfsdk:"network_id"`
	Name             types.String `tfsdk:"name"`
	ListenerID       types.String `tfsdk:"listener_id"`
	Protocol         types.String `tfsdk:"protocol"`
	SourcePorts      types.List   `tfsdk:"source_ports"`
	DestinationPorts types.List   `tfsdk:"destination_ports"`
	Target           types.String `tfsdk:"target"`
	Description      types.String `tfsdk:"description"`
	Status           types.String `tfsdk:"status"`
	CreatedAt        types.String `tfsdk:"created_at"`
	UpdatedAt        types.String `tfsdk:"updated_at"`
}

func NewPortForwardResource() resource.Resource {
	return &portForwardResource{}
}

func (r *portForwardResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_port_forward"
}

func (r *portForwardResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud port forwarding rule.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"network_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the network this port forward belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Name of the port forward.",
			},
			"listener_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the public IP (listener) for this port forward.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"protocol": schema.StringAttribute{
				Required:    true,
				Description: "Protocol: tcp or udp.",
			},
			"source_ports": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Source port ranges.",
			},
			"destination_ports": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Destination port ranges.",
			},
			"target": schema.StringAttribute{
				Required:    true,
				Description: "Target for forwarded traffic: an IP address, or \"@<id>\".",
				Validators: []validator.String{
					portForwardTargetValidator(),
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

func (r *portForwardResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *portForwardResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan portForwardResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq, diags := portForwardModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	pf, err := r.client.PortForward().Create(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating port forward", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, pf.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, pf.ID, func(ctx context.Context, id string) (string, bool, error) {
		f, e := r.client.PortForward().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if f == nil {
			return "", false, nil
		}
		return string(f.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for port forward to be ready", err.Error())
		return
	}

	pf2, err := r.client.PortForward().Get(ctx, pf.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading port forward after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(portForwardToModel(ctx, pf2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *portForwardResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state portForwardResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pf, err := r.client.PortForward().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading port forward", err.Error())
		return
	}
	if pf == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(portForwardToModel(ctx, pf, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *portForwardResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan portForwardResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state portForwardResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sourcePorts, diags := listToStrings(ctx, plan.SourcePorts)
	resp.Diagnostics.Append(diags...)
	destPorts, d := listToStrings(ctx, plan.DestinationPorts)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	pf, err := r.client.PortForward().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedPortForwardRequest{
		Name:             plan.Name.ValueString(),
		Protocol:         model.PortForwardProtocolEnum(plan.Protocol.ValueString()),
		ListenIP:         plan.ListenerID.ValueString(),
		SourcePorts:      sourcePorts,
		DestinationPorts: destPorts,
		Target:           stringToPortForwardTarget(plan.Target.ValueString()),
		Description:      plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating port forward", err.Error())
		return
	}

	err = waitForStatus(ctx, pf.ID, func(ctx context.Context, id string) (string, bool, error) {
		f, e := r.client.PortForward().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if f == nil {
			return "", false, nil
		}
		return string(f.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for port forward update", err.Error())
		return
	}

	pf2, err := r.client.PortForward().Get(ctx, pf.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading port forward after update", err.Error())
		return
	}

	resp.Diagnostics.Append(portForwardToModel(ctx, pf2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *portForwardResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state portForwardResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.PortForward().Delete(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting port forward", err.Error())
	}
}

func (r *portForwardResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func portForwardModelToRequest(ctx context.Context, m *portForwardResourceModel) (*model.PortForwardRequest, diag.Diagnostics) {
	var diags diag.Diagnostics
	sourcePorts, d := listToStrings(ctx, m.SourcePorts)
	diags.Append(d...)
	destPorts, d2 := listToStrings(ctx, m.DestinationPorts)
	diags.Append(d2...)
	return &model.PortForwardRequest{
		Network:          m.NetworkID.ValueString(),
		Name:             m.Name.ValueString(),
		ListenIP:         m.ListenerID.ValueString(),
		Protocol:         model.PortForwardProtocolEnum(m.Protocol.ValueString()),
		SourcePorts:      sourcePorts,
		DestinationPorts: destPorts,
		Target:           stringToPortForwardTarget(m.Target.ValueString()),
		Description:      m.Description.ValueString(),
	}, diags
}

func portForwardToModel(ctx context.Context, pf *model.PortForward, m *portForwardResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(pf.ID)
	m.NetworkID = types.StringValue(pf.Network)
	m.Name = types.StringValue(pf.Name)
	m.ListenerID = types.StringValue(pf.ListenIP)
	m.Protocol = types.StringValue(string(pf.Protocol))
	target, err := portForwardTargetToString(pf.Target)
	if err != nil {
		diags.AddError("Unsupported port forward target", err.Error())
	}
	m.Target = types.StringValue(target)
	m.Description = types.StringValue(pf.Description)
	m.Status = types.StringValue(string(pf.Status))
	m.CreatedAt = types.StringValue(pf.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(pf.UpdatedAt.Format(time.RFC3339))

	sp, d := stringsToListLike(ctx, m.SourcePorts, pf.SourcePorts)
	diags.Append(d...)
	m.SourcePorts = sp

	dp, d2 := stringsToListLike(ctx, m.DestinationPorts, pf.DestinationPorts)
	diags.Append(d2...)
	m.DestinationPorts = dp

	return diags
}
