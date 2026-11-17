package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

// ─── object storage bucket products ──────────────────────────────────────────

type objectStorageBucketProductModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Active              types.Bool   `tfsdk:"active"`
	Unit                types.String `tfsdk:"unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	MinQuotaBytes       types.Int64  `tfsdk:"min_quota_bytes"`
	MaxQuotaBytes       types.Int64  `tfsdk:"max_quota_bytes"`
	DefaultQuotaBytes   types.Int64  `tfsdk:"default_quota_bytes"`
}

var objectStorageBucketProductKind = computeProductKind[osmodel.BucketProduct, objectStorageBucketProductModel]{
	typeName: "object_storage_bucket_product",
	label:    "object storage bucket product",
	attrs: map[string]schema.Attribute{
		"id":                     schema.StringAttribute{Computed: true},
		"name":                   schema.StringAttribute{Computed: true},
		"description":            schema.StringAttribute{Computed: true},
		"active":                 schema.BoolAttribute{Computed: true},
		"unit":                   schema.StringAttribute{Computed: true},
		"weight":                 schema.Int64Attribute{Computed: true},
		"micro_credits_per_unit": schema.Int64Attribute{Computed: true},
		"min_quota_bytes":        schema.Int64Attribute{Computed: true},
		"max_quota_bytes":        schema.Int64Attribute{Computed: true},
		"default_quota_bytes":    schema.Int64Attribute{Computed: true},
	},
	list: func(c sdk.Client, ctx context.Context) (*api.Page[osmodel.BucketProduct], error) {
		return c.OSBucketProduct().List(ctx, nil)
	},
	get: func(c sdk.Client, ctx context.Context, id string) (*osmodel.BucketProduct, error) {
		return c.OSBucketProduct().Get(ctx, id, nil)
	},
	toModel: objectStorageBucketProductAPIToModel,
}

func objectStorageBucketProductAPIToModel(_ context.Context, p *osmodel.BucketProduct) (objectStorageBucketProductModel, diag.Diagnostics) {
	return objectStorageBucketProductModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Active:              types.BoolValue(p.Active),
		Unit:                types.StringValue(string(p.Unit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		MinQuotaBytes:       types.Int64Value(p.MinQuotaBytes),
		MaxQuotaBytes:       types.Int64Value(p.MaxQuotaBytes),
		DefaultQuotaBytes:   types.Int64Value(p.DefaultQuotaBytes),
	}, nil
}

func NewObjectStorageBucketProductsDataSource() datasource.DataSource {
	return &computeProductsDataSource[osmodel.BucketProduct, objectStorageBucketProductModel]{kind: objectStorageBucketProductKind}
}

func NewObjectStorageBucketProductDataSource() datasource.DataSource {
	return &computeProductDataSource[osmodel.BucketProduct, objectStorageBucketProductModel]{kind: objectStorageBucketProductKind}
}
