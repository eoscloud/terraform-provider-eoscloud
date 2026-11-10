package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/organization/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &clientCredentialResource{}
var _ resource.ResourceWithImportState = &clientCredentialResource{}

type clientCredentialResource struct {
	client sdk.Client
}

type clientCredentialResourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	AssignmentID   types.String `tfsdk:"assignment_id"`
	AssignmentType types.String `tfsdk:"assignment_type"`
	Roles          types.List   `tfsdk:"roles"`
	ExpiresAt      types.String `tfsdk:"expires_at"`
	Secret         types.String `tfsdk:"secret"`
	CreatedAt      types.String `tfsdk:"created_at"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
}

func NewClientCredentialResource() resource.Resource {
	return &clientCredentialResource{}
}

func (r *clientCredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_client_credential"
}

func (r *clientCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an OAuth2 client-credentials grant for an eos cloud organization or realm.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the client credential.",
			},
			"assignment_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the organization or realm the credential is assigned to.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"assignment_type": schema.StringAttribute{
				Required:    true,
				Description: "Type of the assignment target: \"organization\" or \"realm\".",
				Validators: []validator.String{
					stringvalidator.OneOf("organization", "realm"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"roles": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Roles granted to the client credential.",
			},
			"expires_at": schema.StringAttribute{
				Required:    true,
				Description: "RFC3339 timestamp at which the credential expires.",
				Validators: []validator.String{
					rfc3339Validator(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"secret": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "Client secret. Only returned by the API on creation.",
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

func (r *clientCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *clientCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan clientCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, diags := listToStrings(ctx, plan.Roles)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	expiresAt, err := time.Parse(time.RFC3339, plan.ExpiresAt.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid expires_at", err.Error())
		return
	}

	cc, err := r.client.ClientCredential().Create(ctx, &model.ClientCredentialRequest{
		Name:           plan.Name.ValueString(),
		AssignmentID:   plan.AssignmentID.ValueString(),
		AssignmentType: plan.AssignmentType.ValueString(),
		Roles:          roles,
		ExpiresAt:      expiresAt,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating client credential", err.Error())
		return
	}

	resp.Diagnostics.Append(clientCredentialToModel(ctx, cc, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *clientCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state clientCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cc, err := r.client.ClientCredential().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading client credential", err.Error())
		return
	}
	if cc == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	// The secret is only ever returned by the API on creation; preserve the
	// value already in state rather than clearing it on refresh.
	secret := state.Secret

	resp.Diagnostics.Append(clientCredentialToModel(ctx, cc, &state)...)
	state.Secret = secret
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *clientCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan clientCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state clientCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, diags := listToStringsPtr(ctx, plan.Roles)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	cc, err := r.client.ClientCredential().UpdatePartial(ctx, state.ID.ValueString(), &model.PatchedClientCredentialRequest{
		Name:  &name,
		Roles: roles,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating client credential", err.Error())
		return
	}

	secret := state.Secret
	resp.Diagnostics.Append(clientCredentialToModel(ctx, cc, &plan)...)
	plan.Secret = secret
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *clientCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state clientCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.ClientCredential().Delete(ctx, state.ID.ValueString()); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting client credential", err.Error())
	}
}

func (r *clientCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func clientCredentialToModel(ctx context.Context, cc *model.ClientCredential, m *clientCredentialResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.StringValue(cc.ID)
	if cc.Name != nil {
		m.Name = types.StringValue(*cc.Name)
	} else {
		m.Name = types.StringNull()
	}
	m.AssignmentID = types.StringValue(cc.AssignmentID)
	m.AssignmentType = types.StringValue(cc.AssignmentType)

	if cc.Secret != nil {
		m.Secret = types.StringValue(*cc.Secret)
	}
	if cc.CreatedAt != nil {
		m.CreatedAt = types.StringValue(cc.CreatedAt.Format(time.RFC3339))
	}
	if cc.UpdatedAt != nil {
		m.UpdatedAt = types.StringValue(cc.UpdatedAt.Format(time.RFC3339))
	}
	if cc.ExpiresAt != nil {
		m.ExpiresAt = types.StringValue(cc.ExpiresAt.Format(time.RFC3339))
	}

	roles, d := stringsToListLike(ctx, m.Roles, cc.Roles)
	diags.Append(d...)
	m.Roles = roles

	return diags
}
