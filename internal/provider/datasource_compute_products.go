package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

// computeProductKind describes one of the typed compute product endpoints
// (vm-products, volume-products, public-ip-products, load-balancer-products).
// P is the API model, M the Terraform model of a single product.
type computeProductKind[P any, M any] struct {
	typeName string // data source type name suffix, e.g. "vm_product"
	label    string // human readable name, e.g. "VM product"
	attrs    map[string]schema.Attribute
	list     func(c sdk.Client, ctx context.Context) (*api.Page[P], error)
	get      func(c sdk.Client, ctx context.Context, id string) (*P, error)
	toModel  func(ctx context.Context, p *P) (M, diag.Diagnostics)
}

// commonProductSchemaAttributes returns the attributes shared by all typed compute products.
func commonProductSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":                     schema.StringAttribute{Computed: true},
		"name":                   schema.StringAttribute{Computed: true},
		"description":            schema.StringAttribute{Computed: true},
		"active":                 schema.BoolAttribute{Computed: true},
		"block_ids":              schema.ListAttribute{Computed: true, ElementType: types.StringType},
		"unit":                   schema.StringAttribute{Computed: true},
		"weight":                 schema.Int64Attribute{Computed: true},
		"micro_credits_per_unit": schema.Int64Attribute{Computed: true},
	}
}

func withCommonProductAttributes(extra map[string]schema.Attribute) map[string]schema.Attribute {
	attrs := commonProductSchemaAttributes()
	maps.Copy(attrs, extra)
	return attrs
}

// ─── list data source ────────────────────────────────────────────────────────

var (
	_ datasource.DataSourceWithConfigure = &computeProductsDataSource[model.VMProduct, vmProductModel]{}
	_ datasource.DataSourceWithConfigure = &computeProductDataSource[model.VMProduct, vmProductModel]{}
)

type computeProductsDataSource[P any, M any] struct {
	client sdk.Client
	kind   computeProductKind[P, M]
}

type computeProductsDataSourceModel[M any] struct {
	Products []M `tfsdk:"products"`
}

func (d *computeProductsDataSource[P, M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.kind.typeName + "s"
}

func (d *computeProductsDataSource[P, M]) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: fmt.Sprintf("Lists all available eos cloud %ss.", d.kind.label),
		Attributes: map[string]schema.Attribute{
			"products": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: d.kind.attrs,
				},
			},
		},
	}
}

func (d *computeProductsDataSource[P, M]) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *computeProductsDataSource[P, M]) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	state := computeProductsDataSourceModel[M]{Products: []M{}}

	page, err := d.kind.list(d.client, ctx)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Error listing %ss", d.kind.label), err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			m, diags := d.kind.toModel(ctx, &page.Results[i])
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
			state.Products = append(state.Products, m)
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ─── single data source ──────────────────────────────────────────────────────

type computeProductDataSource[P any, M any] struct {
	client sdk.Client
	kind   computeProductKind[P, M]
}

type computeProductIDModel struct {
	ID types.String `tfsdk:"id"`
}

func (d *computeProductDataSource[P, M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.kind.typeName
}

func (d *computeProductDataSource[P, M]) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := maps.Clone(d.kind.attrs)
	attrs["id"] = schema.StringAttribute{Required: true, Description: fmt.Sprintf("ID of the %s to look up.", d.kind.label)}
	resp.Schema = schema.Schema{
		Description: fmt.Sprintf("Looks up a single eos cloud %s by ID.", d.kind.label),
		Attributes:  attrs,
	}
}

func (d *computeProductDataSource[P, M]) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *computeProductDataSource[P, M]) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config computeProductIDModel
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &config.ID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := d.kind.get(d.client, ctx, config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Error fetching %s", d.kind.label), err.Error())
		return
	}
	if p == nil {
		resp.Diagnostics.AddError("Product not found", fmt.Sprintf("No %s found with ID %q", d.kind.label, config.ID.ValueString()))
		return
	}

	m, diags := d.kind.toModel(ctx, p)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ─── VM products ─────────────────────────────────────────────────────────────

type vmProductModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Active              types.Bool   `tfsdk:"active"`
	BlockIds            types.List   `tfsdk:"block_ids"`
	Unit                types.String `tfsdk:"unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	Architecture        types.String `tfsdk:"architecture"`
	Category            types.String `tfsdk:"category"`
	CPUCount            types.Int64  `tfsdk:"cpu_count"`
	RAMSize             types.Int64  `tfsdk:"ram_size"`
	NICSpeed            types.Int64  `tfsdk:"nic_speed"`
}

var vmProductKind = computeProductKind[model.VMProduct, vmProductModel]{
	typeName: "vm_product",
	label:    "VM product",
	attrs: withCommonProductAttributes(map[string]schema.Attribute{
		"architecture": schema.StringAttribute{Computed: true, Description: "CPU architecture (amd64, arm64)."},
		"category":     schema.StringAttribute{Computed: true, Description: "VM product category (tiny, standard, cpu-optimized, memory-optimized)."},
		"cpu_count":    schema.Int64Attribute{Computed: true},
		"ram_size":     schema.Int64Attribute{Computed: true},
		"nic_speed":    schema.Int64Attribute{Computed: true},
	}),
	list: func(c sdk.Client, ctx context.Context) (*api.Page[model.VMProduct], error) {
		return c.VMProduct().List(ctx, nil)
	},
	get: func(c sdk.Client, ctx context.Context, id string) (*model.VMProduct, error) {
		return c.VMProduct().Get(ctx, id, nil)
	},
	toModel: vmProductAPIToModel,
}

func vmProductAPIToModel(ctx context.Context, p *model.VMProduct) (vmProductModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	return vmProductModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		Unit:                types.StringValue(string(p.Unit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		Architecture:        types.StringValue(string(p.Architecture)),
		Category:            types.StringValue(string(p.Category)),
		CPUCount:            types.Int64Value(int64(p.CPUCount)),
		RAMSize:             types.Int64Value(int64(p.RAMSize)),
		NICSpeed:            types.Int64Value(int64(p.NICSpeed)),
	}, diags
}

func NewVMProductsDataSource() datasource.DataSource {
	return &computeProductsDataSource[model.VMProduct, vmProductModel]{kind: vmProductKind}
}

func NewVMProductDataSource() datasource.DataSource {
	return &computeProductDataSource[model.VMProduct, vmProductModel]{kind: vmProductKind}
}

// ─── volume products ─────────────────────────────────────────────────────────

type volumeProductModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Active              types.Bool   `tfsdk:"active"`
	BlockIds            types.List   `tfsdk:"block_ids"`
	Unit                types.String `tfsdk:"unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	StorageType         types.String `tfsdk:"storage_type"`
	IOPSLimitRead       types.Int64  `tfsdk:"iops_limit_read"`
	IOPSLimitWrite      types.Int64  `tfsdk:"iops_limit_write"`
}

var volumeProductKind = computeProductKind[model.VolumeProduct, volumeProductModel]{
	typeName: "volume_product",
	label:    "volume product",
	attrs: withCommonProductAttributes(map[string]schema.Attribute{
		"storage_type":     schema.StringAttribute{Computed: true, Description: "Storage type (standard, performance, local)."},
		"iops_limit_read":  schema.Int64Attribute{Computed: true},
		"iops_limit_write": schema.Int64Attribute{Computed: true},
	}),
	list: func(c sdk.Client, ctx context.Context) (*api.Page[model.VolumeProduct], error) {
		return c.VolumeProduct().List(ctx, nil)
	},
	get: func(c sdk.Client, ctx context.Context, id string) (*model.VolumeProduct, error) {
		return c.VolumeProduct().Get(ctx, id, nil)
	},
	toModel: volumeProductAPIToModel,
}

func volumeProductAPIToModel(ctx context.Context, p *model.VolumeProduct) (volumeProductModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	return volumeProductModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		Unit:                types.StringValue(string(p.Unit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		StorageType:         types.StringValue(string(p.StorageType)),
		IOPSLimitRead:       types.Int64Value(int64(p.IOPSLimitRead)),
		IOPSLimitWrite:      types.Int64Value(int64(p.IOPSLimitWrite)),
	}, diags
}

func NewVolumeProductsDataSource() datasource.DataSource {
	return &computeProductsDataSource[model.VolumeProduct, volumeProductModel]{kind: volumeProductKind}
}

func NewVolumeProductDataSource() datasource.DataSource {
	return &computeProductDataSource[model.VolumeProduct, volumeProductModel]{kind: volumeProductKind}
}

// ─── public IP and load balancer products ────────────────────────────────────

// ipFamilyProductModel is shared by public IP and load balancer products,
// which expose the same set of fields.
type ipFamilyProductModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Description         types.String `tfsdk:"description"`
	Active              types.Bool   `tfsdk:"active"`
	BlockIds            types.List   `tfsdk:"block_ids"`
	Unit                types.String `tfsdk:"unit"`
	Weight              types.Int64  `tfsdk:"weight"`
	MicroCreditsPerUnit types.Int64  `tfsdk:"micro_credits_per_unit"`
	IPFamily            types.Int64  `tfsdk:"ip_family"`
}

func ipFamilyProductSchemaAttributes() map[string]schema.Attribute {
	return withCommonProductAttributes(map[string]schema.Attribute{
		"ip_family": schema.Int64Attribute{Computed: true, Description: "IP family (4 or 6)."},
	})
}

var publicIPProductKind = computeProductKind[model.PublicIPProduct, ipFamilyProductModel]{
	typeName: "public_ip_product",
	label:    "public IP product",
	attrs:    ipFamilyProductSchemaAttributes(),
	list: func(c sdk.Client, ctx context.Context) (*api.Page[model.PublicIPProduct], error) {
		return c.PublicIPProduct().List(ctx, nil)
	},
	get: func(c sdk.Client, ctx context.Context, id string) (*model.PublicIPProduct, error) {
		return c.PublicIPProduct().Get(ctx, id, nil)
	},
	toModel: publicIPProductAPIToModel,
}

func publicIPProductAPIToModel(ctx context.Context, p *model.PublicIPProduct) (ipFamilyProductModel, diag.Diagnostics) {
	blockIDs, diags := stringsToList(ctx, p.BlockIds)
	return ipFamilyProductModel{
		ID:                  types.StringValue(p.ID),
		Name:                types.StringValue(p.Name),
		Description:         types.StringValue(p.Description),
		Active:              types.BoolValue(p.Active),
		BlockIds:            blockIDs,
		Unit:                types.StringValue(string(p.Unit)),
		Weight:              types.Int64Value(int64(p.Weight)),
		MicroCreditsPerUnit: types.Int64Value(int64(p.MicroCreditsPerUnit)),
		IPFamily:            types.Int64Value(int64(p.IPFamily)),
	}, diags
}

func NewPublicIPProductsDataSource() datasource.DataSource {
	return &computeProductsDataSource[model.PublicIPProduct, ipFamilyProductModel]{kind: publicIPProductKind}
}

func NewPublicIPProductDataSource() datasource.DataSource {
	return &computeProductDataSource[model.PublicIPProduct, ipFamilyProductModel]{kind: publicIPProductKind}
}

var loadBalancerProductKind = computeProductKind[model.LoadBalancerProduct, ipFamilyProductModel]{
	typeName: "load_balancer_product",
	label:    "load balancer product",
	attrs:    ipFamilyProductSchemaAttributes(),
	list: func(c sdk.Client, ctx context.Context) (*api.Page[model.LoadBalancerProduct], error) {
		return c.LoadBalancerProduct().List(ctx, nil)
	},
	get: func(c sdk.Client, ctx context.Context, id string) (*model.LoadBalancerProduct, error) {
		return c.LoadBalancerProduct().Get(ctx, id, nil)
	},
	toModel: loadBalancerProductAPIToModel,
}

func loadBalancerProductAPIToModel(ctx context.Context, p *model.LoadBalancerProduct) (ipFamilyProductModel, diag.Diagnostics) {
	// LoadBalancerProduct has the same field set as PublicIPProduct.
	return publicIPProductAPIToModel(ctx, (*model.PublicIPProduct)(p))
}

func NewLoadBalancerProductsDataSource() datasource.DataSource {
	return &computeProductsDataSource[model.LoadBalancerProduct, ipFamilyProductModel]{kind: loadBalancerProductKind}
}

func NewLoadBalancerProductDataSource() datasource.DataSource {
	return &computeProductDataSource[model.LoadBalancerProduct, ipFamilyProductModel]{kind: loadBalancerProductKind}
}
