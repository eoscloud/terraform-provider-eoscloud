package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &districtsDataSource{}

type districtsDataSource struct {
	client sdk.Client
}

type districtModel struct {
	ID         types.String `tfsdk:"id"`
	RegionID   types.String `tfsdk:"region_id"`
	DataCenter types.Int64  `tfsdk:"datacenter"`
	Slug       types.String `tfsdk:"slug"`
}

type districtsDataSourceModel struct {
	Districts []districtModel `tfsdk:"districts"`
}

func NewDistrictsDataSource() datasource.DataSource {
	return &districtsDataSource{}
}

func (d *districtsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_districts"
}

func districtSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":         schema.StringAttribute{Computed: true},
		"region_id":  schema.StringAttribute{Computed: true},
		"datacenter": schema.Int64Attribute{Computed: true},
		"slug":       schema.StringAttribute{Computed: true},
	}
}

func (d *districtsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all available eos cloud compute districts (availability zones).",
		Attributes: map[string]schema.Attribute{
			"districts": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: districtSchemaAttributes(),
				},
			},
		},
	}
}

func (d *districtsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *districtsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state districtsDataSourceModel

	page, err := d.client.District().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing compute districts", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			state.Districts = append(state.Districts, districtAPIToModel(&page.Results[i]))
		}
	}

	if state.Districts == nil {
		state.Districts = []districtModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func districtAPIToModel(d *model.District) districtModel {
	return districtModel{
		ID:         types.StringValue(d.ID),
		RegionID:   types.StringValue(d.RegionID),
		DataCenter: types.Int64Value(int64(d.DataCenter)),
		Slug:       types.StringValue(d.Slug),
	}
}
