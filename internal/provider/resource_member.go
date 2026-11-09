package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/organization/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &memberResource{}
var _ resource.ResourceWithImportState = &memberResource{}

type memberResource struct {
	client sdk.Client
}

type memberResourceModel struct {
	ID         types.String `tfsdk:"id"`
	RealmID    types.String `tfsdk:"realm_id"`
	IdentityID types.String `tfsdk:"identity_id"`
	Roles      types.List   `tfsdk:"roles"`
	Email      types.String `tfsdk:"email"`
	Firstname  types.String `tfsdk:"firstname"`
	Lastname   types.String `tfsdk:"lastname"`
}

func NewMemberResource() resource.Resource {
	return &memberResource{}
}

func (r *memberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_member"
}

func (r *memberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a member of an eos cloud organization realm.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"realm_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the realm the member is assigned to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"identity_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the identity to add as a member.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"roles": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Roles assigned to the member within the realm.",
			},
			"email": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"firstname": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"lastname": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *memberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *memberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan memberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, diags := listToStrings(ctx, plan.Roles)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	mbr, err := r.client.Member().Create(ctx, &model.MemberRequest{
		RealmID:    plan.RealmID.ValueString(),
		IdentityID: plan.IdentityID.ValueString(),
		Roles:      roles,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating member", err.Error())
		return
	}

	resp.Diagnostics.Append(memberToModel(ctx, mbr, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *memberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state memberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mbr, err := r.client.Member().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading member", err.Error())
		return
	}
	if mbr == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(memberToModel(ctx, mbr, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *memberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan memberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state memberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, diags := listToStrings(ctx, plan.Roles)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	mbr, err := r.client.Member().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedMemberRequest{
		Roles: &roles,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating member", err.Error())
		return
	}

	resp.Diagnostics.Append(memberToModel(ctx, mbr, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *memberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state memberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Member().Delete(ctx, state.ID.ValueString()); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting member", err.Error())
	}
}

func (r *memberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func memberToModel(ctx context.Context, mbr *model.Member, m *memberResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.StringValue(mbr.ID)
	m.RealmID = types.StringValue(mbr.AssignmentID)
	m.IdentityID = types.StringValue(mbr.IdentityID)

	if mbr.Email != nil {
		m.Email = types.StringValue(*mbr.Email)
	} else {
		m.Email = types.StringNull()
	}
	if mbr.Firstname != nil {
		m.Firstname = types.StringValue(*mbr.Firstname)
	} else {
		m.Firstname = types.StringNull()
	}
	if mbr.Lastname != nil {
		m.Lastname = types.StringValue(*mbr.Lastname)
	} else {
		m.Lastname = types.StringNull()
	}

	roles, d := stringsToListLike(ctx, m.Roles, mbr.Roles)
	diags.Append(d...)
	m.Roles = roles

	return diags
}
