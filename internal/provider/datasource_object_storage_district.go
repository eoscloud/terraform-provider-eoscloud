package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &objectStorageDistrictDataSource{}

type objectStorageDistrictDataSource struct {
	client sdk.Client
}

func NewObjectStorageDistrictDataSource() datasource.DataSource {
	return &objectStorageDistrictDataSource{}
}

func (d *objectStorageDistrictDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_object_storage_district"
}

func (d *objectStorageDistrictDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := objectStorageDistrictSchemaAttributes()
	attrs["id"] = schema.StringAttribute{Required: true, Description: "ID of the object storage district to look up."}
	resp.Schema = schema.Schema{
		Description: "Looks up a single eos cloud object storage district by ID.",
		Attributes:  attrs,
	}
}

func (d *objectStorageDistrictDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *objectStorageDistrictDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state objectStorageDistrictModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.OSDistrict().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing object storage districts", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			if page.Results[i].ID == state.ID.ValueString() {
				state = objectStorageDistrictAPIToModel(&page.Results[i])
				resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
				return
			}
		}
	}

	resp.Diagnostics.AddError(
		"Object storage district not found",
		fmt.Sprintf("No object storage district with ID %q was found.", state.ID.ValueString()),
	)
}
