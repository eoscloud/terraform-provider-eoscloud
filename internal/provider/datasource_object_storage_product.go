package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &objectStorageProductDataSource{}

type objectStorageProductDataSource struct {
	client sdk.Client
}

func NewObjectStorageProductDataSource() datasource.DataSource {
	return &objectStorageProductDataSource{}
}

func (d *objectStorageProductDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_product"
}

func (d *objectStorageProductDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := objectStorageProductSchemaAttributes()
	attrs["id"] = schema.StringAttribute{Required: true, Description: "ID of the object storage product to look up."}
	resp.Schema = schema.Schema{
		Description:        "Looks up a single eos cloud object storage product by ID.",
		DeprecationMessage: objectStorageProductsDeprecationMessage,
		Attributes:         attrs,
	}
}

func (d *objectStorageProductDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *objectStorageProductDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state objectStorageProductModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := d.client.OSBucketProduct().Get(ctx, state.ID.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Error fetching object storage product", err.Error())
		return
	}

	if p == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state = objectStorageProductAPIToModel(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
