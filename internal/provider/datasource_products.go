package provider

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

const productsDeprecationMessage = "Use the typed data sources eoscloud_vm_products, eoscloud_volume_products, " +
	"eoscloud_public_ip_products and eoscloud_load_balancer_products (or their singular variants) instead."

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
		"kind":                   schema.StringAttribute{Computed: true, Description: "Product kind (vm, volume, ip, loadbalancer)."},
		"unit":                   schema.StringAttribute{Computed: true},
		"weight":                 schema.Int64Attribute{Computed: true},
		"micro_credits_per_unit": schema.Int64Attribute{Computed: true},
		"active":                 schema.BoolAttribute{Computed: true},
		"block_ids":              schema.ListAttribute{Computed: true, ElementType: types.StringType},
		"product_data":           schema.StringAttribute{Computed: true, Description: "JSON object with the kind-specific product fields."},
	}
}

func (d *productsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:        "Lists all available eos cloud compute products.",
		DeprecationMessage: productsDeprecationMessage,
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
	products, diags := listAllComputeProducts(ctx, d.client)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state := productsDataSourceModel{Products: products}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// listAllComputeProducts aggregates the typed vm-, volume-, public-ip- and
// load-balancer-products endpoints into the generic product model, replacing
// the deprecated /products endpoint.
func listAllComputeProducts(ctx context.Context, c sdk.Client) ([]productModel, diag.Diagnostics) {
	listers := []func() ([]productModel, diag.Diagnostics){
		func() ([]productModel, diag.Diagnostics) {
			return listComputeProducts(ctx, "VM products", model.KindVM, c.VMProduct().List,
				func(p *model.VMProduct) (productBase, map[string]any) {
					return productBase{p.ID, p.Name, p.Description, p.Active, p.BlockIds, string(p.Unit), p.Weight, p.MicroCreditsPerUnit},
						map[string]any{
							"architecture": p.Architecture,
							"category":     p.Category,
							"cpu_count":    p.CPUCount,
							"ram_size":     p.RAMSize,
							"nic_speed":    p.NICSpeed,
						}
				})
		},
		func() ([]productModel, diag.Diagnostics) {
			return listComputeProducts(ctx, "volume products", model.KindVolume, c.VolumeProduct().List,
				func(p *model.VolumeProduct) (productBase, map[string]any) {
					return productBase{p.ID, p.Name, p.Description, p.Active, p.BlockIds, string(p.Unit), p.Weight, p.MicroCreditsPerUnit},
						map[string]any{
							"storage_type":     p.StorageType,
							"iops_limit_read":  p.IOPSLimitRead,
							"iops_limit_write": p.IOPSLimitWrite,
						}
				})
		},
		func() ([]productModel, diag.Diagnostics) {
			return listComputeProducts(ctx, "public IP products", model.KindIP, c.PublicIPProduct().List,
				func(p *model.PublicIPProduct) (productBase, map[string]any) {
					return productBase{p.ID, p.Name, p.Description, p.Active, p.BlockIds, string(p.Unit), p.Weight, p.MicroCreditsPerUnit},
						map[string]any{"ip_family": p.IPFamily}
				})
		},
		func() ([]productModel, diag.Diagnostics) {
			return listComputeProducts(ctx, "load balancer products", model.KindLoadBalancer, c.LoadBalancerProduct().List,
				func(p *model.LoadBalancerProduct) (productBase, map[string]any) {
					return productBase{p.ID, p.Name, p.Description, p.Active, p.BlockIds, string(p.Unit), p.Weight, p.MicroCreditsPerUnit},
						map[string]any{"ip_family": p.IPFamily}
				})
		},
	}

	var diags diag.Diagnostics
	products := []productModel{}
	for _, list := range listers {
		m, d := list()
		diags.Append(d...)
		if diags.HasError() {
			return nil, diags
		}
		products = append(products, m...)
	}
	return products, diags
}

// listComputeProducts lists one typed product endpoint and converts the
// results into the generic product model.
func listComputeProducts[P any](
	ctx context.Context,
	label string,
	kind model.KindEnum,
	list func(ctx context.Context, filter url.Values) (*api.Page[P], error),
	split func(p *P) (productBase, map[string]any),
) ([]productModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	page, err := list(ctx, nil)
	if err != nil {
		diags.AddError("Error listing "+label, err.Error())
		return nil, diags
	}
	if page == nil {
		return nil, diags
	}

	products := make([]productModel, 0, len(page.Results))
	for i := range page.Results {
		base, data := split(&page.Results[i])
		m, d := productAPIToModel(ctx, base, kind, data)
		diags.Append(d...)
		products = append(products, m)
	}
	return products, diags
}

// productBase holds the fields common to all typed compute products.
type productBase struct {
	ID                  string
	Name                string
	Description         string
	Active              bool
	BlockIds            []string
	Unit                string
	Weight              int
	MicroCreditsPerUnit int
}

func productAPIToModel(ctx context.Context, p productBase, kind model.KindEnum, data map[string]any) (productModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	pdJSON := ""
	if len(data) > 0 {
		b, err := json.Marshal(data)
		if err != nil {
			diags.AddError("Error encoding product_data", err.Error())
		} else {
			pdJSON = string(b)
		}
	}
	return productModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Kind:                types.StringValue(string(kind)),
		Unit:                types.StringValue(p.Unit),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		ProductData:         types.StringValue(pdJSON),
	}, diags
}
