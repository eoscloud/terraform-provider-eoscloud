package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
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

	products, diags := listComputeProducts(ctx, d.client)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Products = products

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// listComputeProducts aggregates the VM, volume, public IP and load balancer
// product endpoints into a single list of products.
func listComputeProducts(ctx context.Context, client sdk.Client) ([]productModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	products := []productModel{}

	diags.Append(appendProducts(ctx, &products, "VM", client.VMProduct().List, vmProductAPIToModel)...)
	diags.Append(appendProducts(ctx, &products, "volume", client.VolumeProduct().List, volumeProductAPIToModel)...)
	diags.Append(appendProducts(ctx, &products, "public IP", client.PublicIPProduct().List, publicIPProductAPIToModel)...)
	diags.Append(appendProducts(ctx, &products, "load balancer", client.LoadBalancerProduct().List, loadBalancerProductAPIToModel)...)
	if diags.HasError() {
		return nil, diags
	}

	return products, diags
}

// appendProducts lists one product endpoint and appends the converted results to products.
func appendProducts[T any](
	ctx context.Context,
	products *[]productModel,
	label string,
	list func(context.Context, url.Values) (*api.Page[T], error),
	convert func(context.Context, *T) (productModel, diag.Diagnostics),
) diag.Diagnostics {
	var diags diag.Diagnostics

	page, err := list(ctx, nil)
	if err != nil {
		diags.AddError(fmt.Sprintf("Error listing %s products", label), err.Error())
		return diags
	}
	if page == nil {
		return diags
	}

	for i := range page.Results {
		m, d := convert(ctx, &page.Results[i])
		diags.Append(d...)
		*products = append(*products, m)
	}
	return diags
}

// productBase holds the fields shared by all compute product kinds.
type productBase struct {
	ID                  string
	Name                string
	Description         string
	Kind                model.KindEnum
	Unit                model.UnitEnum
	Weight              int
	MicroCreditsPerUnit int
	Active              bool
	BlockIds            []string
}

func productAPIToModel(ctx context.Context, p productBase, productData any) (productModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	pdJSON, err := json.Marshal(productData)
	if err != nil {
		diags.AddError("Error encoding product data", err.Error())
	}
	return productModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Kind:                types.StringValue(string(p.Kind)),
		Unit:                types.StringValue(string(p.Unit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		ProductData:         types.StringValue(string(pdJSON)),
	}, diags
}

func vmProductAPIToModel(ctx context.Context, p *model.VMProduct) (productModel, diag.Diagnostics) {
	return productAPIToModel(ctx, productBase{
		ID: p.ID, Name: p.Name, Description: p.Description, Kind: model.KindVM,
		Unit: p.Unit, Weight: p.Weight, MicroCreditsPerUnit: p.MicroCreditsPerUnit,
		Active: p.Active, BlockIds: p.BlockIds,
	}, map[string]any{
		"architecture": p.Architecture,
		"optimization": p.Optimization,
		"cpu_count":    p.CPUCount,
		"ram_size":     p.RAMSize,
		"nic_speed":    p.NICSpeed,
	})
}

func volumeProductAPIToModel(ctx context.Context, p *model.VolumeProduct) (productModel, diag.Diagnostics) {
	return productAPIToModel(ctx, productBase{
		ID: p.ID, Name: p.Name, Description: p.Description, Kind: model.KindVolume,
		Unit: p.Unit, Weight: p.Weight, MicroCreditsPerUnit: p.MicroCreditsPerUnit,
		Active: p.Active, BlockIds: p.BlockIds,
	}, map[string]any{
		"storage_type": p.StorageType,
		"iops_limit":   p.IOPSLimit,
	})
}

func publicIPProductAPIToModel(ctx context.Context, p *model.PublicIPProduct) (productModel, diag.Diagnostics) {
	return productAPIToModel(ctx, productBase{
		ID: p.ID, Name: p.Name, Description: p.Description, Kind: model.KindIP,
		Unit: p.Unit, Weight: p.Weight, MicroCreditsPerUnit: p.MicroCreditsPerUnit,
		Active: p.Active, BlockIds: p.BlockIds,
	}, map[string]any{
		"ip_family": p.IPFamily,
	})
}

func loadBalancerProductAPIToModel(ctx context.Context, p *model.LoadBalancerProduct) (productModel, diag.Diagnostics) {
	return productAPIToModel(ctx, productBase{
		ID: p.ID, Name: p.Name, Description: p.Description, Kind: model.KindLoadBalancer,
		Unit: p.Unit, Weight: p.Weight, MicroCreditsPerUnit: p.MicroCreditsPerUnit,
		Active: p.Active, BlockIds: p.BlockIds,
	}, map[string]any{
		"ip_family": p.IPFamily,
	})
}
