package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &districtDataSource{}

type districtDataSource struct {
	client sdk.Client
}

func NewDistrictDataSource() datasource.DataSource {
	return &districtDataSource{}
}

func (d *districtDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_district"
}

func (d *districtDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := districtSchemaAttributes()
	attrs["id"] = schema.StringAttribute{Required: true, Description: "ID of the compute district to look up."}
	resp.Schema = schema.Schema{
		Description: "Looks up a single eos cloud compute district (availability zone) by ID.",
		Attributes:  attrs,
	}
}

func (d *districtDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *districtDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state districtModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.District().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing compute districts", err.Error())
		return
	}

	if page != nil {
		for i := range page.Results {
			if page.Results[i].ID == state.ID.ValueString() {
				state = districtAPIToModel(&page.Results[i])
				resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
				return
			}
		}
	}

	resp.Diagnostics.AddError(
		"Compute district not found",
		fmt.Sprintf("No compute district with ID %q was found.", state.ID.ValueString()),
	)
}
