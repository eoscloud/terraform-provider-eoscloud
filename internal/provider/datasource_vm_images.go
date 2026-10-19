package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &vmImagesDataSource{}

type vmImagesDataSource struct {
	client sdk.Client
}

type vmImageModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Architecture types.String `tfsdk:"architecture"`
}

type vmImagesDataSourceModel struct {
	VMImages []vmImageModel `tfsdk:"vm_images"`
}

func NewVMImagesDataSource() datasource.DataSource {
	return &vmImagesDataSource{}
}

func (d *vmImagesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_images"
}

func vmImageSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":           schema.StringAttribute{Computed: true},
		"name":         schema.StringAttribute{Computed: true},
		"architecture": schema.StringAttribute{Computed: true, Description: "CPU architecture: amd64 or arm64."},
	}
}

func (d *vmImagesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all available eos cloud VM images.",
		Attributes: map[string]schema.Attribute{
			"vm_images": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: vmImageSchemaAttributes(),
				},
			},
		},
	}
}

func (d *vmImagesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *vmImagesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state vmImagesDataSourceModel

	page, err := d.client.VMImage().List(ctx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing VM images", err.Error())
		return
	}

	if page != nil {
		for _, img := range page.Results {
			state.VMImages = append(state.VMImages, vmImageModel{
				ID:           types.StringValue(img.ID),
				Name:         types.StringValue(img.Name),
				Architecture: types.StringValue(string(img.Architecture)),
			})
		}
	}

	if state.VMImages == nil {
		state.VMImages = []vmImageModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
