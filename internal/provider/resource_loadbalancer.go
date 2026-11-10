package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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

var _ resource.Resource = &loadBalancerResource{}
var _ resource.ResourceWithImportState = &loadBalancerResource{}

type loadBalancerResource struct {
	client sdk.Client
}

type loadBalancerResourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	Listener         types.String `tfsdk:"listener"`
	Protocol         types.String `tfsdk:"protocol"`
	SourcePorts      types.List   `tfsdk:"source_ports"`
	DestinationPorts types.List   `tfsdk:"destination_ports"`
	DistrictID       types.String `tfsdk:"district_id"`
	TargetGroupID    types.String `tfsdk:"target_group_id"`
	ProductID        types.String `tfsdk:"product_id"`
	IPFamily         types.Int64  `tfsdk:"ip_family"`
	Description      types.String `tfsdk:"description"`
	Status           types.String `tfsdk:"status"`
	CreatedAt        types.String `tfsdk:"created_at"`
	UpdatedAt        types.String `tfsdk:"updated_at"`
}

func NewLoadBalancerResource() resource.Resource {
	return &loadBalancerResource{}
}

func (r *loadBalancerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer"
}

func (r *loadBalancerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud load balancer.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the load balancer.",
			},
			"listener": schema.StringAttribute{
				Computed:    true,
				Description: "The listener (public IP) address of the load balancer.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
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
			"district_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the district (availability zone) the load balancer is created in.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"target_group_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the target group that receives the load-balanced traffic.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"product_id": schema.StringAttribute{
				Computed:    true,
				Description: "ID of the product (SKU) backing this load balancer.",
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
				Description: "Description of the load balancer.",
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

func (r *loadBalancerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *loadBalancerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan loadBalancerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq, diags := loadBalancerModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	lb, err := r.client.LoadBalancer().Create(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating load balancer", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, lb.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, lb.ID, func(ctx context.Context, id string) (string, bool, error) {
		l, e := r.client.LoadBalancer().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if l == nil {
			return "", false, nil
		}
		return string(l.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for load balancer to be ready", err.Error())
		return
	}

	lb2, err := r.client.LoadBalancer().Get(ctx, lb.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading load balancer after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(loadBalancerToModel(ctx, lb2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *loadBalancerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state loadBalancerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	lb, err := r.client.LoadBalancer().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading load balancer", err.Error())
		return
	}
	if lb == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(loadBalancerToModel(ctx, lb, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *loadBalancerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan loadBalancerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state loadBalancerResourceModel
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

	lb, err := r.client.LoadBalancer().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedLoadBalancerRequest{
		Name:             plan.Name.ValueString(),
		Protocol:         model.LoadBalancerProtocolEnum(plan.Protocol.ValueString()),
		SourcePorts:      sourcePorts,
		DestinationPorts: destPorts,
		Description:      plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating load balancer", err.Error())
		return
	}

	err = waitForStatus(ctx, lb.ID, func(ctx context.Context, id string) (string, bool, error) {
		l, e := r.client.LoadBalancer().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if l == nil {
			return "", false, nil
		}
		return string(l.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for load balancer update", err.Error())
		return
	}

	lb2, err := r.client.LoadBalancer().Get(ctx, lb.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading load balancer after update", err.Error())
		return
	}

	resp.Diagnostics.Append(loadBalancerToModel(ctx, lb2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *loadBalancerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state loadBalancerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.client.LoadBalancer().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting load balancer", err.Error())
		return
	}

	getter := func(ctx context.Context, id string) (string, bool, error) {
		l, e := r.client.LoadBalancer().Get(ctx, id, nil)
		if e != nil {
			if isNotFound(e) {
				return "", false, nil
			}
			return "", false, e
		}
		if l == nil {
			return "", false, nil
		}
		return string(l.Status), true, nil
	}
	if err := waitForStatus(ctx, id, getter, "deleted"); err != nil {
		resp.Diagnostics.AddError("Error waiting for load balancer to be deleted", err.Error())
	}
}

func (r *loadBalancerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func loadBalancerModelToRequest(ctx context.Context, m *loadBalancerResourceModel) (*model.LoadBalancerRequest, diag.Diagnostics) {
	var diags diag.Diagnostics
	sourcePorts, d := listToStrings(ctx, m.SourcePorts)
	diags.Append(d...)
	destPorts, d2 := listToStrings(ctx, m.DestinationPorts)
	diags.Append(d2...)
	return &model.LoadBalancerRequest{
		Name:             m.Name.ValueString(),
		Protocol:         model.LoadBalancerProtocolEnum(m.Protocol.ValueString()),
		SourcePorts:      sourcePorts,
		DestinationPorts: destPorts,
		DistrictID:       m.DistrictID.ValueString(),
		TargetGroupID:    m.TargetGroupID.ValueString(),
		IpFamily:         model.IpFamilyEnum(m.IPFamily.ValueInt64()),
		Description:      m.Description.ValueString(),
	}, diags
}

func loadBalancerToModel(ctx context.Context, lb *model.LoadBalancer, m *loadBalancerResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(lb.ID)
	m.Name = types.StringValue(lb.Name)
	m.Listener = types.StringValue(lb.Listener)
	m.Protocol = types.StringValue(string(lb.Protocol))
	m.DistrictID = types.StringValue(lb.DistrictID)
	m.TargetGroupID = types.StringValue(lb.TargetGroupID)
	m.ProductID = types.StringValue(lb.ProductID)
	m.Description = types.StringValue(lb.Description)
	m.Status = types.StringValue(string(lb.Status))
	m.CreatedAt = types.StringValue(lb.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(lb.UpdatedAt.Format(time.RFC3339))

	sp, d := stringsToListLike(ctx, m.SourcePorts, lb.SourcePorts)
	diags.Append(d...)
	m.SourcePorts = sp

	dp, d2 := stringsToListLike(ctx, m.DestinationPorts, lb.DestinationPorts)
	diags.Append(d2...)
	m.DestinationPorts = dp

	return diags
}
