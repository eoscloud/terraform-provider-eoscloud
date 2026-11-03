package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &objectStorageProductsDataSource{}

const objectStorageProductsDeprecationMessage = "Use the data sources eoscloud_object_storage_bucket_products " +
	"or eoscloud_object_storage_bucket_product instead."

type objectStorageProductsDataSource struct {
	client sdk.Client
}

type objectStorageProductModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Unit                types.String `tfsdk:"unit"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	Active              types.Bool   `tfsdk:"active"`
}

type objectStorageProductsDataSourceModel struct {
	Products []objectStorageProductModel `tfsdk:"products"`
}

func NewObjectStorageProductsDataSource() datasource.DataSource {
	return &objectStorageProductsDataSource{}
}

func (d *objectStorageProductsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_products"
}

func objectStorageProductSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":                     schema.StringAttribute{Computed: true},
		"name":                   schema.StringAttribute{Computed: true},
		"description":            schema.StringAttribute{Computed: true},
		"unit":                   schema.StringAttribute{Computed: true},
		"micro_credits_per_unit": schema.Int64Attribute{Computed: true},
		"weight":                 schema.Int64Attribute{Computed: true},
		"active":                 schema.BoolAttribute{Computed: true},
	}
}

func (d *objectStorageProductsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:        "Lists all available eos cloud object storage products.",
		DeprecationMessage: objectStorageProductsDeprecationMessage,
		Attributes: map[string]schema.Attribute{
			"products": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: objectStorageProductSchemaAttributes(),
				},
			},
		},
	}
}

func (d *objectStorageProductsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(sdk.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data", "Expected sdk.Client")
		return
	}
	d.client = client
}

func (d *objectStorageProductsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state objectStorageProductsDataSourceModel

	page, err := d.client.OSBucketProduct().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing object storage products", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			state.Products = append(state.Products, objectStorageProductAPIToModel(&page.Results[i]))
		}
	}

	if state.Products == nil {
		state.Products = []objectStorageProductModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func objectStorageProductAPIToModel(p *osmodel.BucketProduct) objectStorageProductModel {
	return objectStorageProductModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Unit:                types.StringValue(string(p.Unit)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		Active:              types.BoolValue(p.Active),
	}
}
