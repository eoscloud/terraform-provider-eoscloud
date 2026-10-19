package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &productsDataSource{}

type productsDataSource struct {
	client sdk.Client
}

type productModel struct {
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

type productsDataSourceModel struct {
	Products []productModel `tfsdk:"products"`
}

func NewProductsDataSource() datasource.DataSource {
	return &productsDataSource{}
}

func (d *productsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_products"
}

func productSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":                     schema.StringAttribute{Computed: true},
		"name":                   schema.StringAttribute{Computed: true},
		"description":            schema.StringAttribute{Computed: true},
		"kind":                   schema.StringAttribute{Computed: true},
		"unit":                   schema.StringAttribute{Computed: true},
		"weight":                 schema.Int64Attribute{Computed: true},
		"micro_credits_per_unit": schema.Int64Attribute{Computed: true},
		"active":                 schema.BoolAttribute{Computed: true},
		"block_ids":              schema.ListAttribute{Computed: true, ElementType: types.StringType},
		"product_data":           schema.StringAttribute{Computed: true, Description: "Raw JSON product-specific data."},
	}
}

func (d *productsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all available eos cloud compute products.",
		Attributes: map[string]schema.Attribute{
			"products": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: productSchemaAttributes(),
				},
			},
		},
	}
}

func (d *productsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *productsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state productsDataSourceModel

	page, err := d.client.Product().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing products", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			m, diags := productAPIToModel(ctx, &page.Results[i])
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
			state.Products = append(state.Products, m)
		}
	}

	if state.Products == nil {
		state.Products = []productModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func productAPIToModel(ctx context.Context, p *model.Product) (productModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	pdJSON := ""
	if p.ProductData != nil {
		pdJSON = string(p.ProductData)
	}
	return productModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Kind:                types.StringValue(p.Kind),
		Unit:                types.StringValue(p.Unit),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		ProductData:         types.StringValue(pdJSON),
	}, diags
}
