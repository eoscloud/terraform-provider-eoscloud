package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &blockDataSource{}

type blockDataSource struct {
	client sdk.Client
}

type blockDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	RegionID     types.String `tfsdk:"region_id"`
	Name         types.String `tfsdk:"name"`
	District     types.Int64  `tfsdk:"district"`
	Identifier   types.String `tfsdk:"identifier"`
	Architecture types.String `tfsdk:"architecture"`
	Optimization types.String `tfsdk:"optimization"`
}

func NewBlockDataSource() datasource.DataSource {
	return &blockDataSource{}
}

func (d *blockDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_block"
}

func (d *blockDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a single eos cloud block (availability zone) by ID.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Required: true, Description: "ID of the block to look up."},
			"region_id":    schema.StringAttribute{Computed: true},
			"name":         schema.StringAttribute{Computed: true},
			"district":     schema.Int64Attribute{Computed: true},
			"identifier":   schema.StringAttribute{Computed: true},
			"architecture": schema.StringAttribute{Computed: true},
			"optimization": schema.StringAttribute{Computed: true},
		},
	}
}

func (d *blockDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *blockDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config blockDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.Block().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing blocks", err.Error())
		return
	}

	if page == nil {
		resp.Diagnostics.AddError("Block not found", fmt.Sprintf("No block found with ID %q", config.ID.ValueString()))
		return
	}

	for _, b := range page.Results {
		if b.ID == config.ID.ValueString() {
			config.RegionID = types.StringValue(b.RegionID)
			config.Name = types.StringValue(b.Name)
			config.District = types.Int64Value(int64(b.District))
			config.Identifier = types.StringValue(b.Identifier)
			config.Architecture = types.StringValue(string(b.Architecture))
			config.Optimization = types.StringValue(string(b.Optimization))
			resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
			return
		}
	}

	resp.Diagnostics.AddError("Block not found", fmt.Sprintf("No block found with ID %q", config.ID.ValueString()))
}
