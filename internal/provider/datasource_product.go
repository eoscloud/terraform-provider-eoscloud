package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &productDataSource{}

type productDataSource struct {
	client sdk.Client
}

type productDataSourceModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Kind                types.String `tfsdk:"kind"`
	Unit                types.String `tfsdk:"unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	Active              types.Bool   `tfsdk:"active"`
	BlockIds            types.List   `tfsdk:"block_ids"`
	ProductData         types.String `tfsdk:"product_data"`
}

func NewProductDataSource() datasource.DataSource {
	return &productDataSource{}
}

func (d *productDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_product"
}

func (d *productDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := productSchemaAttributes()
	// Override id to be required for lookup
	attrs["id"] = schema.StringAttribute{Required: true, Description: "ID of the product to look up."}
	resp.Schema = schema.Schema{
		Description: "Looks up a single eos cloud compute product by ID.",
		Attributes:  attrs,
	}
}

func (d *productDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *productDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config productDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.Product().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing products", err.Error())
		return
	}

	if page == nil {
		resp.Diagnostics.AddError("Product not found", fmt.Sprintf("No product found with ID %q", config.ID.ValueString()))
		return
	}

	for i := range page.Results {
		p := &page.Results[i]
		if p.ID == config.ID.ValueString() {
			m, diags := productAPIToModel(ctx, p)
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
			state := productDataSourceModel(m)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}

	resp.Diagnostics.AddError("Product not found", fmt.Sprintf("No product found with ID %q", config.ID.ValueString()))
}
