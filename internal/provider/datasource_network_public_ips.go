package provider

import (
	"context"
	"net/url"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &networkPublicIPsDataSource{}

// networkPublicIPsDataSource lists the public IPs attached to a network,
// including the default IPv4/IPv6 addresses the platform automatically
// creates for it. It is meant to be paired with an `import` block so those
// platform-managed eoscloud_public_ip objects are pulled into state without a
// manual `terraform import` command.
type networkPublicIPsDataSource struct {
	client sdk.Client
}

// publicIPDataModel mirrors publicIPResourceModel (internal/provider/resource_public_ip.go)
// field-for-field, since both represent the same backend model.PublicIP.
type publicIPDataModel struct {
	ID          types.String `tfsdk:"id"`
	IP          types.String `tfsdk:"ip"`
	IPFamily    types.Int64  `tfsdk:"ip_family"`
	Description types.String `tfsdk:"description"`
	Default     types.Bool   `tfsdk:"default"`
	NetworkID   types.String `tfsdk:"network_id"`
	VMID        types.String `tfsdk:"vm_id"`
	Status      types.String `tfsdk:"status"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

type networkPublicIPsDataSourceModel struct {
	NetworkID types.String        `tfsdk:"network_id"`
	PublicIPs []publicIPDataModel `tfsdk:"public_ips"`
}

func NewNetworkPublicIPsDataSource() datasource.DataSource {
	return &networkPublicIPsDataSource{}
}

func (d *networkPublicIPsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_public_ips"
}

func (d *networkPublicIPsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the public IPs attached to a network, including the default IPv4/IPv6 addresses the platform automatically creates for it.",
		Attributes: map[string]schema.Attribute{
			"network_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the network to list public IPs for.",
			},
			"public_ips": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":          schema.StringAttribute{Computed: true},
						"ip":          schema.StringAttribute{Computed: true, Description: "The assigned IP address."},
						"ip_family":   schema.Int64Attribute{Computed: true, Description: "IP address family: 4 for IPv4, 6 for IPv6."},
						"description": schema.StringAttribute{Computed: true},
						"default":     schema.BoolAttribute{Computed: true, Description: "Whether this is the default public IP for the network."},
						"network_id":  schema.StringAttribute{Computed: true},
						"vm_id":       schema.StringAttribute{Computed: true, Description: "ID of the VM this public IP is attached to (if any)."},
						"status":      schema.StringAttribute{Computed: true},
						"created_at":  schema.StringAttribute{Computed: true},
						"updated_at":  schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *networkPublicIPsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *networkPublicIPsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config networkPublicIPsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	page, err := d.client.PublicIP().List(ctx, url.Values{"network_id": []string{config.NetworkID.ValueString()}})
	if err != nil {
		resp.Diagnostics.AddError("Error listing network public IPs", err.Error())
		return
	}

	state := networkPublicIPsDataSourceModel{NetworkID: config.NetworkID}
	if page != nil {
		for _, ip := range page.Results {
			state.PublicIPs = append(state.PublicIPs, publicIPToDataModel(&ip))
		}
	}
	if state.PublicIPs == nil {
		state.PublicIPs = []publicIPDataModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func publicIPToDataModel(p *model.PublicIP) publicIPDataModel {
	m := publicIPDataModel{
		ID:          types.StringValue(p.ID),
		IPFamily:    types.Int64Value(int64(p.IPFamily)),
		Description: types.StringValue(p.Description),
		Default:     types.BoolValue(p.Default),
		NetworkID:   types.StringValue(p.Network),
		Status:      types.StringValue(string(p.Status)),
		CreatedAt:   types.StringValue(p.CreatedAt.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(p.UpdatedAt.Format(time.RFC3339)),
	}
	if p.IP != nil {
		m.IP = types.StringValue(*p.IP)
	} else {
		m.IP = types.StringNull()
	}
	if p.VM != nil {
		m.VMID = types.StringValue(*p.VM)
	} else {
		m.VMID = types.StringNull()
	}
	return m
}
