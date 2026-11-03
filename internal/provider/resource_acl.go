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
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &aclResource{}
var _ resource.ResourceWithImportState = &aclResource{}

const (
	aclReadyPollInterval = 3 * time.Second
	aclReadyTimeout      = 5 * time.Minute
)

type aclResource struct {
	client sdk.Client
}

type aclResourceModel struct {
	ID          types.String `tfsdk:"id"`
	BlockID     types.String `tfsdk:"block_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewACLResource() resource.Resource {
	return &aclResource{}
}

func (r *aclResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_acl"
}

func (r *aclResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud Access Control List (ACL).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"block_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the block where the ACL is created.",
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

func (r *aclResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *aclResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan aclResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	acl, err := r.client.ACL().Create(ctx, &model.ACLRequest{
		Block:       plan.BlockID.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating ACL", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, acl.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, acl.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.ACL().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL to be ready", err.Error())
		return
	}

	acl2, err := r.client.ACL().Get(ctx, acl.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading ACL after creation", err.Error())
		return
	}

	aclToModel(acl2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *aclResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state aclResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	acl, err := r.client.ACL().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading ACL", err.Error())
		return
	}
	if acl == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	aclToModel(acl, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *aclResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan aclResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state aclResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ACL client uses ACLRequest for partial update; send all fields
	acl, err := r.client.ACL().UpdatePartial(ctx, state.ID.ValueString(), &model.ACLRequest{
		Block:       state.BlockID.ValueString(),
		Name:        state.Name.ValueString(),
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating ACL", err.Error())
		return
	}

	err = waitForStatus(ctx, acl.ID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.ACL().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(model.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL update", err.Error())
		return
	}

	acl2, err := r.client.ACL().Get(ctx, acl.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading ACL after update", err.Error())
		return
	}

	aclToModel(acl2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *aclResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state aclResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := waitForACLReady(ctx, r.client, id); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error waiting for ACL to be ready before delete", err.Error())
		return
	}

	if err := r.client.ACL().Delete(ctx, id); err != nil {
		if isNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting ACL", err.Error())
		return
	}

	getter := func(ctx context.Context, id string) (string, bool, error) {
		a, e := r.client.ACL().Get(ctx, id, nil)
		if e != nil {
			if isNotFound(e) {
				return "", false, nil
			}
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}
	if err := waitForStatus(ctx, id, getter, "deleted"); err != nil {
		resp.Diagnostics.AddError("Error waiting for ACL to be deleted", err.Error())
	}
}

func (r *aclResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func waitForACLReady(ctx context.Context, client sdk.Client, aclID string) error {
	interval := aclReadyPollInterval
	if overridePollInterval > 0 {
		interval = overridePollInterval
	}
	return waitForStatusWith(ctx, aclID, func(ctx context.Context, id string) (string, bool, error) {
		a, e := client.ACL().Get(ctx, id, nil)
		if e != nil {
			if isNotFound(e) {
				return "", false, nil
			}
			return "", false, e
		}
		if a == nil {
			return "", false, nil
		}
		return string(a.Status), true, nil
	}, string(model.StatusReady), interval, aclReadyTimeout)
}

func aclToModel(a *model.ACL, m *aclResourceModel) {
	m.ID = types.StringValue(a.ID)
	m.BlockID = types.StringValue(a.Block)
	m.Name = types.StringValue(a.Name)
	m.Description = types.StringValue(a.Description)
	m.Status = types.StringValue(string(a.Status))
	m.CreatedAt = types.StringValue(a.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(a.UpdatedAt.Format(time.RFC3339))
}
