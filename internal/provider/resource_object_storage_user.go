package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &objectStorageUserResource{}
var _ resource.ResourceWithImportState = &objectStorageUserResource{}

type objectStorageUserResource struct {
	client sdk.Client
}

type objectStorageUserResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	DistrictID  types.String `tfsdk:"district_id"`
	UserID      types.String `tfsdk:"user_id"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
	AccessKey   types.String `tfsdk:"access_key"`
	SecretKey   types.String `tfsdk:"secret_key"`
}

func NewObjectStorageUserResource() resource.Resource {
	return &objectStorageUserResource{}
}

func (r *objectStorageUserResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_user"
}

func (r *objectStorageUserResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud object storage user. This is the S3 credential-bearing principal; creating one surfaces an access_key/secret_key pair.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the object storage user.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"district_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the object storage district. Use the eoscloud_object_storage_districts data source to discover available districts.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"user_id": schema.StringAttribute{
				Computed:    true,
				Description: "ID of the user associated with the object storage user.",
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
			"created_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Computed: true,
			},
			"access_key": schema.StringAttribute{
				Computed:    true,
				Description: "S3 access key for this user. Set by the API on creation.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"secret_key": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "S3 secret key for this user. Set by the API on creation. Sensitive — store securely. Note: importing an existing user will not populate secret_key — the API returns it only at creation time. Use a fresh resource to capture credentials, or store them out-of-band on creation.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *objectStorageUserResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *objectStorageUserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan objectStorageUserResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	userReq := &osmodel.UserRequest{
		Name:       plan.Name.ValueString(),
		DistrictID: plan.DistrictID.ValueString(),
	}
	if !plan.Description.IsNull() {
		desc := plan.Description.ValueString()
		userReq.Description = &desc
	}

	acct, err := r.client.OSUser().Create(ctx, userReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating object storage user", err.Error())
		return
	}

	// Capture create-only credentials before any subsequent Get clobbers them.
	// The API returns AccessKey/SecretKey only in the POST response; GETs omit them.
	plan.AccessKey = types.StringValue(acct.AccessKey)
	plan.SecretKey = types.StringValue(acct.SecretKey)

	// Persist the id and the create-only credentials immediately: they are
	// lost if a later step fails, and the secret key cannot be read again.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, acct.ID,
		partialAttr{"access_key", acct.AccessKey},
		partialAttr{"secret_key", acct.SecretKey},
	)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, acct.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.OSUser().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(osmodel.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for object storage user to be ready", err.Error())
		return
	}

	acct2, err := r.client.OSUser().Get(ctx, acct.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading object storage user after creation", err.Error())
		return
	}

	objectStorageUserToModel(acct2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *objectStorageUserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state objectStorageUserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	acct, err := r.client.OSUser().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading object storage user", err.Error())
		return
	}
	if acct == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	objectStorageUserToModel(acct, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *objectStorageUserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan objectStorageUserResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state objectStorageUserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	desc := plan.Description.ValueString()
	acct, err := r.client.OSUser().UpdatePartial(ctx, state.ID.ValueString(), &osmodel.PatchedUserRequest{
		Description: &desc,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating object storage user", err.Error())
		return
	}

	err = waitForStatus(ctx, acct.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.OSUser().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(osmodel.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for object storage user update", err.Error())
		return
	}

	acct2, err := r.client.OSUser().Get(ctx, acct.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading object storage user after update", err.Error())
		return
	}

	objectStorageUserToModel(acct2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *objectStorageUserResource) statusGetter(ctx context.Context, id string) (string, bool, error) {
	a, e := r.client.OSUser().Get(ctx, id, nil)
	return waitGetterResult(a, e, func(a *osmodel.User) string { return string(a.Status) })
}

func (r *objectStorageUserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state objectStorageUserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(deleteAndWait(
		ctx,
		state.ID.ValueString(),
		"object storage user",
		r.client.OSUser().Delete,
		r.statusGetter,
	)...)
}

func (r *objectStorageUserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// objectStorageUserToModel maps an API User to the resource model.
// AccessKey and SecretKey are preserved from m when the input lacks them (GET responses don't echo credentials).
func objectStorageUserToModel(a *osmodel.User, m *objectStorageUserResourceModel) {
	m.ID = types.StringValue(a.ID)
	m.Name = types.StringValue(a.Name)
	m.DistrictID = types.StringValue(a.DistrictID)
	if a.Description != nil {
		m.Description = types.StringValue(*a.Description)
	} else {
		m.Description = types.StringNull()
	}
	m.UserID = types.StringValue(a.AccountID)
	m.Status = types.StringValue(string(a.Status))
	m.CreatedAt = types.StringValue(a.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(a.UpdatedAt.Format(time.RFC3339))
	if a.AccessKey != "" {
		m.AccessKey = types.StringValue(a.AccessKey)
	}
	if a.SecretKey != "" {
		m.SecretKey = types.StringValue(a.SecretKey)
	}
}
