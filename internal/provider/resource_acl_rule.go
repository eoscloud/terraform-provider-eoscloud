package provider

import (
	"context"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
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

var _ resource.Resource = &aclRuleResource{}
var _ resource.ResourceWithImportState = &aclRuleResource{}

type aclRuleResource struct {
	client sdk.Client
}

type aclRuleResourceModel struct {
	ID               types.String `tfsdk:"id"`
	ACLID            types.String `tfsdk:"acl_id"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	Status           types.String `tfsdk:"status"`
	Action           types.String `tfsdk:"action"`
	Protocol         types.String `tfsdk:"protocol"`
	Sources          types.List   `tfsdk:"sources"`
	Destinations     types.List   `tfsdk:"destinations"`
	SourcePorts      types.List   `tfsdk:"source_ports"`
	DestinationPorts types.List   `tfsdk:"destination_ports"`
	ICMPType         types.String `tfsdk:"icmp_type"`
	ICMPCode         types.String `tfsdk:"icmp_code"`
	CreatedAt        types.String `tfsdk:"created_at"`
	UpdatedAt        types.String `tfsdk:"updated_at"`
}

// aclLocks serializes rule mutations per parent ACL, since the ACL is
// reconfigured whenever one of its rules changes.
var aclLocks sync.Map

func lockACL(aclID string) func() {
	m, _ := aclLocks.LoadOrStore(aclID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (r *aclRuleResource) waitForParentACL(ctx context.Context, aclID string) error {
	return waitForACLReady(ctx, r.client, aclID)
}

func NewACLRuleResource() resource.Resource {
	return &aclRuleResource{}
}

func (r *aclRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_acl_rule"
}

func (r *aclRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud ACL Rule.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"acl_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the ACL this rule belongs to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Name of the ACL rule.",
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
			"action": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Rule action: allow or drop.",
			},
			"protocol": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Protocol: tcp, udp, icmp4, icmp6, or any.",
			},
			"sources": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Source selectors: IP ranges or addresses, or \"@<id>\" / \"+<id>\".",
				Validators: []validator.List{
					listvalidator.ValueStringsAre(aclSelectorValidator()),
				},
			},
			"destinations": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Destination selectors: IP ranges or addresses, or \"@<id>\" / \"+<id>\".",
				Validators: []validator.List{
					listvalidator.ValueStringsAre(aclSelectorValidator()),
				},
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
			"icmp_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "ICMP type (for ICMP protocols).",
			},
			"icmp_code": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "ICMP code (for ICMP protocols).",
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

func (r *aclRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *aclRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan aclRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq, diags := aclRuleModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockACL(plan.ACLID.ValueString())()
	if err := r.waitForParentACL(ctx, plan.ACLID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error waiting for parent ACL to be ready", err.Error())
		return
	}

	rule, err := r.client.ACLRule().Create(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating ACL rule", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, rule.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, rule.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.ACLRule().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL rule to be ready", err.Error())
		return
	}

	rule2, err := r.client.ACLRule().Get(ctx, rule.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading ACL rule after creation", err.Error())
		return
	}

	resp.Diagnostics.Append(aclRuleToModel(ctx, rule2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *aclRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state aclRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.ACLRule().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading ACL rule", err.Error())
		return
	}
	if rule == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(aclRuleToModel(ctx, rule, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *aclRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan aclRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state aclRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq, diags := aclRuleModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockACL(state.ACLID.ValueString())()
	if err := r.waitForParentACL(ctx, state.ACLID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error waiting for parent ACL to be ready", err.Error())
		return
	}

	rule, err := r.client.ACLRule().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedACLRuleRequest{
		Name:             updateReq.Name,
		Description:      updateReq.Description,
		Action:           updateReq.Action,
		Protocol:         updateReq.Protocol,
		Sources:          updateReq.Sources,
		Destinations:     updateReq.Destinations,
		SourcePorts:      updateReq.SourcePorts,
		DestinationPorts: updateReq.DestinationPorts,
		ICMPType:         updateReq.ICMPType,
		ICMPCode:         updateReq.ICMPCode,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating ACL rule", err.Error())
		return
	}

	err = waitForStatus(ctx, rule.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.ACLRule().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL rule update", err.Error())
		return
	}

	rule2, err := r.client.ACLRule().Get(ctx, rule.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading ACL rule after update", err.Error())
		return
	}

	resp.Diagnostics.Append(aclRuleToModel(ctx, rule2, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *aclRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state aclRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if aclID := state.ACLID.ValueString(); aclID != "" {
		defer lockACL(aclID)()
		r.waitForParentACLOnDelete(ctx, aclID, &resp.Diagnostics)
	}

	if err := r.client.ACLRule().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting ACL rule", err.Error())
		return
	}

	if err := waitForStatus(ctx, id, r.deletedStatusGetter, "deleted"); err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL rule to be deleted", err.Error())
	}
}

func (r *aclRuleResource) waitForParentACLOnDelete(ctx context.Context, aclID string, diags *diag.Diagnostics) {
	err := r.waitForParentACL(ctx, aclID)
	if err != nil && !isNotFound(err) {
		diags.AddWarning("Parent ACL not ready before rule delete", err.Error())
	}
}

func (r *aclRuleResource) deletedStatusGetter(ctx context.Context, id string) (string, bool, error) {
	a, err := r.client.ACLRule().Get(ctx, id, nil)
	if err != nil {
		if isNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if a == nil {
		return "", false, nil
	}
	return string(a.Status), true, nil
}

func (r *aclRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func aclRuleModelToRequest(ctx context.Context, m *aclRuleResourceModel) (*model.ACLRuleRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	sources, d := listToACLSelectorsPtr(ctx, m.Sources)
	diags.Append(d...)
	destinations, d := listToACLSelectorsPtr(ctx, m.Destinations)
	diags.Append(d...)
	sourcePorts, d := listToStringsPtr(ctx, m.SourcePorts)
	diags.Append(d...)
	destPorts, d := listToStringsPtr(ctx, m.DestinationPorts)
	diags.Append(d...)

	return &model.ACLRuleRequest{
		ACL:              m.ACLID.ValueString(),
		Name:             m.Name.ValueString(),
		Description:      m.Description.ValueString(),
		Action:           model.ActionEnum(m.Action.ValueString()),
		Protocol:         model.ACLRuleProtocolEnum(m.Protocol.ValueString()),
		Sources:          sources,
		Destinations:     destinations,
		SourcePorts:      sourcePorts,
		DestinationPorts: destPorts,
		ICMPType:         m.ICMPType.ValueString(),
		ICMPCode:         m.ICMPCode.ValueString(),
	}, diags
}

func aclRuleToModel(ctx context.Context, r *model.ACLRule, m *aclRuleResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(r.ID)
	m.ACLID = types.StringValue(r.ACL)
	m.Name = types.StringValue(r.Name)
	m.Description = types.StringValue(r.Description)
	m.Status = types.StringValue(string(r.Status))
	m.Action = types.StringValue(string(r.Action))
	m.Protocol = types.StringValue(string(r.Protocol))
	m.ICMPType = types.StringValue(r.ICMPType)
	m.ICMPCode = types.StringValue(r.ICMPCode)
	m.CreatedAt = types.StringValue(r.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(r.UpdatedAt.Format(time.RFC3339))

	sources, d := aclSelectorsToList(ctx, m.Sources, r.Sources)
	diags.Append(d...)
	m.Sources = sources

	destinations, d := aclSelectorsToList(ctx, m.Destinations, r.Destinations)
	diags.Append(d...)
	m.Destinations = destinations

	sourcePorts, d := stringsToListLike(ctx, m.SourcePorts, r.SourcePorts)
	diags.Append(d...)
	m.SourcePorts = sourcePorts

	destPorts, d := stringsToListLike(ctx, m.DestinationPorts, r.DestinationPorts)
	diags.Append(d...)
	m.DestinationPorts = destPorts

	return diags
}
