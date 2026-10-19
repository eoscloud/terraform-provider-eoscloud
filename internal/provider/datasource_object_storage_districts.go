package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &objectStorageDistrictsDataSource{}

type objectStorageDistrictsDataSource struct {
	client sdk.Client
}

type objectStorageDistrictModel struct {
	ID              types.String `tfsdk:"id"`
	RegionID        types.String `tfsdk:"region_id"`
	Slug            types.String `tfsdk:"slug"`
	BlockStorageURL types.String `tfsdk:"block_storage_url"`
}

type objectStorageDistrictsDataSourceModel struct {
	Districts []objectStorageDistrictModel `tfsdk:"districts"`
}

func NewObjectStorageDistrictsDataSource() datasource.DataSource {
	return &objectStorageDistrictsDataSource{}
}

func (d *objectStorageDistrictsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_districts"
}

func objectStorageDistrictSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":                schema.StringAttribute{Computed: true},
		"region_id":         schema.StringAttribute{Computed: true},
		"slug":              schema.StringAttribute{Computed: true},
		"block_storage_url": schema.StringAttribute{Computed: true},
	}
}

func (d *objectStorageDistrictsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all available eos cloud object storage districts.",
		Attributes: map[string]schema.Attribute{
			"districts": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: objectStorageDistrictSchemaAttributes(),
				},
			},
		},
	}
}

func (d *objectStorageDistrictsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *objectStorageDistrictsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state objectStorageDistrictsDataSourceModel

	page, err := d.client.OSDistrict().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing object storage districts", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			state.Districts = append(state.Districts, objectStorageDistrictAPIToModel(&page.Results[i]))
		}
	}

	if state.Districts == nil {
		state.Districts = []objectStorageDistrictModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func objectStorageDistrictAPIToModel(d *osmodel.District) objectStorageDistrictModel {
	return objectStorageDistrictModel{
		ID:              types.StringValue(d.ID),
		RegionID:        types.StringValue(d.RegionID),
		Slug:            types.StringValue(d.Slug),
		BlockStorageURL: types.StringValue(d.BlockStorageURL),
	}
}
