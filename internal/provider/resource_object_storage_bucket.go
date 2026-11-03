package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ resource.Resource = &objectStorageBucketResource{}
var _ resource.ResourceWithImportState = &objectStorageBucketResource{}

type objectStorageBucketResource struct {
	client sdk.Client
}

type objectStorageBucketResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	ProductID   types.String `tfsdk:"product_id"`
	DistrictID  types.String `tfsdk:"district_id"`
	Quota       types.Int64  `tfsdk:"quota"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func NewObjectStorageBucketResource() resource.Resource {
	return &objectStorageBucketResource{}
}

func (r *objectStorageBucketResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_bucket"
}

func (r *objectStorageBucketResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an eos cloud object storage bucket. Quota can only be increased; to reduce a bucket's quota you must recreate it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the bucket.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Description of the bucket.",
			},
			"product_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the object storage product (storage tier). Use the eoscloud_object_storage_bucket_products data source to discover available products.",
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
			"quota": schema.Int64Attribute{
				Required:    true,
				Description: "Storage quota for the bucket in MB. Can only be increased; use the Grow action. To reduce quota, recreate the bucket.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplaceIf(
						bucketQuotaShrinkRequiresReplace,
						"Bucket replacement is required when quota is decreased.",
						"Bucket replacement is required when quota is decreased.",
					),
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
		},
	}
}

// bucketQuotaShrinkRequiresReplace is an Int64RequiresReplaceIfFunc that triggers
// replacement when the planned quota is less than the current state quota.
// Quota can only grow in-place via Grow; shrinking requires destroy+recreate.
func bucketQuotaShrinkRequiresReplace(_ context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	if req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if req.PlanValue.ValueInt64() < req.StateValue.ValueInt64() {
		resp.RequiresReplace = true
		resp.Diagnostics.AddAttributeWarning(
			req.Path,
			"quota shrink requires replacement",
			"Reducing bucket quota requires the resource to be destroyed and recreated.",
		)
	}
}

func (r *objectStorageBucketResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *objectStorageBucketResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan objectStorageBucketResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var descPtr *string
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		d := plan.Description.ValueString()
		descPtr = &d
	}

	bucket, err := r.client.OSBucket().Create(ctx, &osmodel.BucketRequest{
		Name:        plan.Name.ValueString(),
		Description: descPtr,
		ProductID:   plan.ProductID.ValueString(),
		DistrictID:  plan.DistrictID.ValueString(),
		Quota:       int(plan.Quota.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating object storage bucket", err.Error())
		return
	}

	// Persist the id now so a failure below leaves a tainted resource in state
	// instead of an orphan.
	resp.Diagnostics.Append(savePartialState(ctx, req.Plan, &resp.State, bucket.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = waitForStatus(ctx, bucket.ID, func(ctx context.Context, id string) (string, bool, error) {
		b, e := r.client.OSBucket().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if b == nil {
			return "", false, nil
		}
		return string(b.Status), true, nil
	}, string(osmodel.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for object storage bucket to be ready", err.Error())
		return
	}

	bucket2, err := r.client.OSBucket().Get(ctx, bucket.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading object storage bucket after creation", err.Error())
		return
	}

	objectStorageBucketToModel(bucket2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *objectStorageBucketResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state objectStorageBucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, err := r.client.OSBucket().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading object storage bucket", err.Error())
		return
	}
	if bucket == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	objectStorageBucketToModel(bucket, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

//nolint:gocognit // existing complexity, also flagged by SonarQube (go:S3776); refactor separately
func (r *objectStorageBucketResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan objectStorageBucketResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state objectStorageBucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var descPtr *string
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		d := plan.Description.ValueString()
		descPtr = &d
	}
	bucket, err := r.client.OSBucket().UpdatePartial(ctx, state.ID.ValueString(), &osmodel.PatchedBucketRequest{
		Description: descPtr,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating object storage bucket", err.Error())
		return
	}

	err = waitForStatus(ctx, bucket.ID, func(ctx context.Context, id string) (string, bool, error) {
		b, e := r.client.OSBucket().Get(ctx, id, nil)
		if e != nil {
			return "", false, e
		}
		if b == nil {
			return "", false, nil
		}
		return string(b.Status), true, nil
	}, string(osmodel.StatusReady))
	if err != nil {
		resp.Diagnostics.AddError("Error waiting for object storage bucket update", err.Error())
		return
	}

	// Handle quota changes via the Grow action (positive delta only).
	// Quota decreases are blocked at plan time (RequiresReplace), so we only
	// need to handle the increase case here.
	if plan.Quota.ValueInt64() > state.Quota.ValueInt64() {
		bucketID := state.ID.ValueString()
		if _, err := r.client.OSBucket().Grow(ctx, &bucketID, &osmodel.BucketGrowRequest{
			Quota: int(plan.Quota.ValueInt64()),
		}); err != nil {
			resp.Diagnostics.AddError("Error growing object storage bucket quota", err.Error())
			return
		}

		err = waitForStatus(ctx, bucketID, func(ctx context.Context, id string) (string, bool, error) {
			b, e := r.client.OSBucket().Get(ctx, id, nil)
			if e != nil {
				return "", false, e
			}
			if b == nil {
				return "", false, nil
			}
			return string(b.Status), true, nil
		}, string(osmodel.StatusReady))
		if err != nil {
			resp.Diagnostics.AddError("Error waiting for object storage bucket quota grow", err.Error())
			return
		}
	}

	bucket2, err := r.client.OSBucket().Get(ctx, bucket.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading object storage bucket after update", err.Error())
		return
	}

	objectStorageBucketToModel(bucket2, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *objectStorageBucketResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state objectStorageBucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.OSBucket().Delete(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting object storage bucket", err.Error())
	}
}

func (r *objectStorageBucketResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func objectStorageBucketToModel(b *osmodel.Bucket, m *objectStorageBucketResourceModel) {
	m.ID = types.StringValue(b.ID)
	m.Name = types.StringValue(b.Name)
	if b.Description != nil {
		m.Description = types.StringValue(*b.Description)
	} else {
		m.Description = types.StringNull()
	}
	m.ProductID = types.StringValue(b.ProductID)
	m.DistrictID = types.StringValue(b.DistrictID)
	m.Quota = types.Int64Value(int64(b.Quota))
	m.Status = types.StringValue(string(b.Status))
	m.CreatedAt = types.StringValue(b.CreatedAt.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(b.UpdatedAt.Format(time.RFC3339))
}
