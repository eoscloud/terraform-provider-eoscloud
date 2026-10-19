package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &vmImageDataSource{}

type vmImageDataSource struct {
	client sdk.Client
}

type vmImageDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Architecture types.String `tfsdk:"architecture"`
}

func NewVMImageDataSource() datasource.DataSource {
	return &vmImageDataSource{}
}

func (d *vmImageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_image"
}

func (d *vmImageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a single eos cloud VM image by ID.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Required: true, Description: "ID of the VM image to look up."},
			"name":         schema.StringAttribute{Computed: true},
			"architecture": schema.StringAttribute{Computed: true},
		},
	}
}

func (d *vmImageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *vmImageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config vmImageDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.VMImage().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing VM images", err.Error())
		return
	}

	if page == nil {
		resp.Diagnostics.AddError("VM image not found", fmt.Sprintf("No VM image found with ID %q", config.ID.ValueString()))
		return
	}

	for _, img := range page.Results {
		if img.ID == config.ID.ValueString() {
			config.Name = types.StringValue(img.Name)
			config.Architecture = types.StringValue(string(img.Architecture))
			resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
			return
		}
	}

	resp.Diagnostics.AddError("VM image not found", fmt.Sprintf("No VM image found with ID %q", config.ID.ValueString()))
}
