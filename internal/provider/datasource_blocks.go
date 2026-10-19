package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &blocksDataSource{}

type blocksDataSource struct {
	client sdk.Client
}

type blockModel struct {
	ID           types.String `tfsdk:"id"`
	RegionID     types.String `tfsdk:"region_id"`
	Name         types.String `tfsdk:"name"`
	District     types.Int64  `tfsdk:"district"`
	Identifier   types.String `tfsdk:"identifier"`
	Architecture types.String `tfsdk:"architecture"`
	Optimization types.String `tfsdk:"optimization"`
}

type blocksDataSourceModel struct {
	Blocks []blockModel `tfsdk:"blocks"`
}

func NewBlocksDataSource() datasource.DataSource {
	return &blocksDataSource{}
}

func (d *blocksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_blocks"
}

func (d *blocksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all available eos cloud blocks (availability zones).",
		Attributes: map[string]schema.Attribute{
			"blocks": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: blockSchemaAttributes(),
				},
			},
		},
	}
}

func blockSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":           schema.StringAttribute{Computed: true},
		"region_id":    schema.StringAttribute{Computed: true},
		"name":         schema.StringAttribute{Computed: true},
		"district":     schema.Int64Attribute{Computed: true},
		"identifier":   schema.StringAttribute{Computed: true},
		"architecture": schema.StringAttribute{Computed: true, Description: "CPU architecture: amd64 or arm64."},
		"optimization": schema.StringAttribute{Computed: true, Description: "Optimization type: d (general), g (GPU), a (ARM), c (compute), m (memory)."},
	}
}

func (d *blocksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *blocksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state blocksDataSourceModel

	page, err := d.client.Block().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing blocks", err.Error())
		return
	}

	if page != nil {
		for _, b := range page.Results {
			state.Blocks = append(state.Blocks, blockModel{
				ID:           types.StringValue(b.ID),
				RegionID:     types.StringValue(b.RegionID),
				Name:         types.StringValue(b.Name),
				District:     types.Int64Value(int64(b.District)),
				Identifier:   types.StringValue(b.Identifier),
				Architecture: types.StringValue(string(b.Architecture)),
				Optimization: types.StringValue(string(b.Optimization)),
			})
		}
	}

	if state.Blocks == nil {
		state.Blocks = []blockModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
