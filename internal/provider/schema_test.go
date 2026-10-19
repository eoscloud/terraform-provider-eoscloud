package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	eoscloud "go.eoscloud.io/go-eoscloud/eoscloud"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

// newTestClient returns an sdk.Client backed by a no-op eoscloud client for testing.
// It makes no HTTP calls at construction time.
func newTestClient() sdk.Client {
	return sdk.Wrap(eoscloud.NewClient())
}

// ─── Provider ─────────────────────────────────────────────────────────────────

var _ = Describe("EoscloudProvider", func() {
	ctx := context.Background()
	p := New("test")()

	Describe("Metadata", func() {
		It("sets TypeName to 'eoscloud' and version", func() {
			req := provider.MetadataRequest{}
			resp := &provider.MetadataResponse{}
			p.Metadata(ctx, req, resp)
			Expect(resp.TypeName).To(Equal("eoscloud"))
			Expect(resp.Version).To(Equal("test"))
		})
	})

	Describe("Schema", func() {
		It("defines token, domain, client_id, client_secret and token_store_dir attributes", func() {
			req := provider.SchemaRequest{}
			resp := &provider.SchemaResponse{}
			p.Schema(ctx, req, resp)
			Expect(resp.Diagnostics).To(BeEmpty())
			attrs := resp.Schema.Attributes
			Expect(attrs).NotTo(HaveKey("realm"))
			Expect(attrs).NotTo(HaveKey("organization"))
			Expect(attrs).To(HaveKey("token"))
			Expect(attrs).To(HaveKey("domain"))
			Expect(attrs).To(HaveKey("client_id"))
			Expect(attrs).To(HaveKey("client_secret"))
			Expect(attrs).To(HaveKey("token_store_dir"))
		})
	})

	Describe("Resources", func() {
		It("returns 17 resource factories by default (load-balancer and network-peering features behind disabled feature flags)", func() {
			Expect(p.Resources(ctx)).To(HaveLen(17))
		})

		It("returns 18 resource factories when the load-balancer feature flag is enabled", func() {
			GinkgoT().Setenv(loadBalancerEnvVar, "true")
			Expect(p.Resources(ctx)).To(HaveLen(18))
		})

		It("returns 18 resource factories when the network-peering feature flag is enabled", func() {
			GinkgoT().Setenv(networkPeeringsEnvVar, "true")
			Expect(p.Resources(ctx)).To(HaveLen(18))
		})

		It("returns 19 resource factories when all feature flags are enabled", func() {
			GinkgoT().Setenv(loadBalancerEnvVar, "true")
			GinkgoT().Setenv(networkPeeringsEnvVar, "true")
			Expect(p.Resources(ctx)).To(HaveLen(19))
		})
	})

	Describe("DataSources", func() {
		It("returns 14 data source factories", func() {
			Expect(p.DataSources(ctx)).To(HaveLen(14))
		})
	})
})

// ─── Resource helpers ─────────────────────────────────────────────────────────

// testResourceSchemaAndMeta calls Schema and Metadata, returns the attribute map.
func testResourceSchemaAndMeta(r resource.Resource, expectedSuffix string) map[string]any {
	ctx := context.Background()

	metaResp := &resource.MetadataResponse{}
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "eoscloud"}, metaResp)
	Expect(metaResp.TypeName).To(Equal("eoscloud_" + expectedSuffix))

	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	Expect(schemaResp.Diagnostics).To(BeEmpty())
	Expect(schemaResp.Schema.Attributes).NotTo(BeEmpty())

	out := make(map[string]any)
	for k := range schemaResp.Schema.Attributes {
		out[k] = struct{}{}
	}
	return out
}

// testResourceConfigure exercises all three Configure paths for a resource.
func testResourceConfigure(r resource.Resource) {
	ctx := context.Background()
	rc := r.(resource.ResourceWithConfigure)

	By("nil ProviderData → no error")
	nilResp := &resource.ConfigureResponse{}
	rc.Configure(ctx, resource.ConfigureRequest{ProviderData: nil}, nilResp)
	Expect(nilResp.Diagnostics).To(BeEmpty())

	By("valid sdk.Client → no error")
	okResp := &resource.ConfigureResponse{}
	rc.Configure(ctx, resource.ConfigureRequest{ProviderData: newTestClient()}, okResp)
	Expect(okResp.Diagnostics).To(BeEmpty())

	By("wrong type → error diagnostic")
	badResp := &resource.ConfigureResponse{}
	rc.Configure(ctx, resource.ConfigureRequest{ProviderData: "not-a-client"}, badResp)
	Expect(badResp.Diagnostics).NotTo(BeEmpty())
}

// testDatasourceSchemaAndMeta calls Schema and Metadata, returns the attribute map.
func testDatasourceSchemaAndMeta(d datasource.DataSource, expectedSuffix string) map[string]any {
	ctx := context.Background()

	metaResp := &datasource.MetadataResponse{}
	d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "eoscloud"}, metaResp)
	Expect(metaResp.TypeName).To(Equal("eoscloud_" + expectedSuffix))

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	Expect(schemaResp.Diagnostics).To(BeEmpty())
	Expect(schemaResp.Schema.Attributes).NotTo(BeEmpty())

	out := make(map[string]any)
	for k := range schemaResp.Schema.Attributes {
		out[k] = struct{}{}
	}
	return out
}

// testDatasourceConfigure exercises all three Configure paths for a datasource.
func testDatasourceConfigure(d datasource.DataSource) {
	ctx := context.Background()
	dc := d.(datasource.DataSourceWithConfigure)

	By("nil ProviderData → no error")
	nilResp := &datasource.ConfigureResponse{}
	dc.Configure(ctx, datasource.ConfigureRequest{ProviderData: nil}, nilResp)
	Expect(nilResp.Diagnostics).To(BeEmpty())

	By("valid sdk.Client → no error")
	okResp := &datasource.ConfigureResponse{}
	dc.Configure(ctx, datasource.ConfigureRequest{ProviderData: newTestClient()}, okResp)
	Expect(okResp.Diagnostics).To(BeEmpty())

	By("wrong type → error diagnostic")
	badResp := &datasource.ConfigureResponse{}
	dc.Configure(ctx, datasource.ConfigureRequest{ProviderData: 42}, badResp)
	Expect(badResp.Diagnostics).NotTo(BeEmpty())
}

// ─── Resources ────────────────────────────────────────────────────────────────

var _ = Describe("networkResource", func() {
	r := NewNetworkResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "network")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("block_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("status"))
		Expect(attrs).To(HaveKey("dns_zone"))
		Expect(attrs).To(HaveKey("v4_prefix"))
		Expect(attrs).To(HaveKey("v6_prefix"))
		Expect(attrs).To(HaveKey("acl_ids"))
		Expect(attrs).To(HaveKey("created_at"))
		Expect(attrs).To(HaveKey("updated_at"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("aclResource", func() {
	r := NewACLResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "acl")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("block_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("aclRuleResource", func() {
	r := NewACLRuleResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "acl_rule")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("acl_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("action"))
		Expect(attrs).To(HaveKey("protocol"))
		Expect(attrs).To(HaveKey("sources"))
		Expect(attrs).To(HaveKey("destinations"))
		Expect(attrs).To(HaveKey("source_ports"))
		Expect(attrs).To(HaveKey("destination_ports"))
		Expect(attrs).To(HaveKey("icmp_type"))
		Expect(attrs).To(HaveKey("icmp_code"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("vmResource", func() {
	r := NewVMResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "vm")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("block_id"))
		Expect(attrs).To(HaveKey("product_id"))
		Expect(attrs).To(HaveKey("network_id"))
		Expect(attrs).To(HaveKey("image_id"))
		Expect(attrs).To(HaveKey("template_id"))
		Expect(attrs).To(HaveKey("disk_size"))
		Expect(attrs).To(HaveKey("user_data"))
		Expect(attrs).To(HaveKey("ipv4"))
		Expect(attrs).To(HaveKey("ipv6"))
		Expect(attrs).To(HaveKey("power_state"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("volumeResource", func() {
	r := NewVolumeResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "volume")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("block_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("capacity"))
		Expect(attrs).To(HaveKey("root_disk"))
		Expect(attrs).To(HaveKey("vm_id"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("volumeAttachmentResource", func() {
	r := NewVolumeAttachmentResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "volume_attachment")
		Expect(attrs).To(HaveKey("volume_id"))
		Expect(attrs).To(HaveKey("vm_id"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("publicIPResource", func() {
	r := NewPublicIPResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "public_ip")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("ip"))
		Expect(attrs).To(HaveKey("ip_family"))
		Expect(attrs).To(HaveKey("network_id"))
		Expect(attrs).To(HaveKey("vm_id"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("publicIPAttachmentResource", func() {
	r := NewPublicIPAttachmentResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "public_ip_attachment")
		Expect(attrs).To(HaveKey("public_ip_id"))
		Expect(attrs).To(HaveKey("vm_id"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("portForwardResource", func() {
	r := NewPortForwardResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "port_forward")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("network_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("listener_id"))
		Expect(attrs).To(HaveKey("protocol"))
		Expect(attrs).To(HaveKey("source_ports"))
		Expect(attrs).To(HaveKey("destination_ports"))
		Expect(attrs).To(HaveKey("target"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("loadBalancerResource", func() {
	r := NewLoadBalancerResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "load_balancer")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("listener"))
		Expect(attrs).To(HaveKey("protocol"))
		Expect(attrs).To(HaveKey("source_ports"))
		Expect(attrs).To(HaveKey("destination_ports"))
		Expect(attrs).To(HaveKey("district_id"))
		Expect(attrs).To(HaveKey("target_group_id"))
		Expect(attrs).To(HaveKey("product_id"))
		Expect(attrs).To(HaveKey("ip_family"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("status"))
		Expect(attrs).To(HaveKey("created_at"))
		Expect(attrs).To(HaveKey("updated_at"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("snapshotResource", func() {
	r := NewSnapshotResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "snapshot")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("vm_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("templateResource", func() {
	r := NewTemplateResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "template")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("vm_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("block_id"))
		Expect(attrs).To(HaveKey("image_id"))
		Expect(attrs).To(HaveKey("disk_size"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("vmGroupResource", func() {
	r := NewVMGroupResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "vm_group")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("district_id"))
		Expect(attrs).To(HaveKey("vm_ids"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("networkPeeringResource", func() {
	r := NewNetworkPeeringResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "network_peering")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("district_id"))
		Expect(attrs).To(HaveKey("network_ids"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("realmResource", func() {
	r := NewRealmResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "realm")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("organization_id"))
		Expect(attrs).To(HaveKey("grid"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("memberResource", func() {
	r := NewMemberResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "member")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("realm_id"))
		Expect(attrs).To(HaveKey("identity_id"))
		Expect(attrs).To(HaveKey("roles"))
		Expect(attrs).To(HaveKey("email"))
		Expect(attrs).To(HaveKey("firstname"))
		Expect(attrs).To(HaveKey("lastname"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("clientCredentialResource", func() {
	r := NewClientCredentialResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "client_credential")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("assignment_id"))
		Expect(attrs).To(HaveKey("assignment_type"))
		Expect(attrs).To(HaveKey("roles"))
		Expect(attrs).To(HaveKey("expires_at"))
		Expect(attrs).To(HaveKey("secret"))
		Expect(attrs).To(HaveKey("created_at"))
		Expect(attrs).To(HaveKey("updated_at"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

// ─── Data Sources ─────────────────────────────────────────────────────────────

var _ = Describe("blocksDataSource", func() {
	d := NewBlocksDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "blocks")
		Expect(attrs).To(HaveKey("blocks"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("blockDataSource", func() {
	d := NewBlockDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "block")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("region_id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("district"))
		Expect(attrs).To(HaveKey("identifier"))
		Expect(attrs).To(HaveKey("architecture"))
		Expect(attrs).To(HaveKey("optimization"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("districtsDataSource", func() {
	d := NewDistrictsDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "districts")
		Expect(attrs).To(HaveKey("districts"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("districtDataSource", func() {
	d := NewDistrictDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "district")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("region_id"))
		Expect(attrs).To(HaveKey("datacenter"))
		Expect(attrs).To(HaveKey("slug"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("productsDataSource", func() {
	d := NewProductsDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "products")
		Expect(attrs).To(HaveKey("products"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("productDataSource", func() {
	d := NewProductDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "product")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("kind"))
		Expect(attrs).To(HaveKey("block_ids"))
		Expect(attrs).To(HaveKey("product_data"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("vmImagesDataSource", func() {
	d := NewVMImagesDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "vm_images")
		Expect(attrs).To(HaveKey("vm_images"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("vmImageDataSource", func() {
	d := NewVMImageDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "vm_image")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("architecture"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("objectStorageUserResource", func() {
	r := NewObjectStorageUserResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "object_storage_user")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("district_id"))
		Expect(attrs).To(HaveKey("description"))
		Expect(attrs).To(HaveKey("user_id"))
		Expect(attrs).To(HaveKey("status"))
		Expect(attrs).To(HaveKey("access_key"))
		Expect(attrs).To(HaveKey("secret_key"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("objectStorageBucketResource", func() {
	r := NewObjectStorageBucketResource()

	It("has correct schema and metadata", func() {
		attrs := testResourceSchemaAndMeta(r, "object_storage_bucket")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("name"))
		Expect(attrs).To(HaveKey("product_id"))
		Expect(attrs).To(HaveKey("district_id"))
		Expect(attrs).To(HaveKey("quota"))
		Expect(attrs).To(HaveKey("status"))
	})

	It("configures correctly", func() { testResourceConfigure(r) })
})

var _ = Describe("objectStorageDistrictsDataSource", func() {
	d := NewObjectStorageDistrictsDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "object_storage_districts")
		Expect(attrs).To(HaveKey("districts"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("objectStorageDistrictDataSource", func() {
	d := NewObjectStorageDistrictDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "object_storage_district")
		Expect(attrs).To(HaveKey("id"))
		Expect(attrs).To(HaveKey("region_id"))
		Expect(attrs).To(HaveKey("slug"))
		Expect(attrs).To(HaveKey("block_storage_url"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("membersDataSource", func() {
	d := NewMembersDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "members")
		Expect(attrs).To(HaveKey("assignment_id"))
		Expect(attrs).To(HaveKey("assignment_type"))
		Expect(attrs).To(HaveKey("members"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})

var _ = Describe("networkPublicIPsDataSource", func() {
	d := NewNetworkPublicIPsDataSource()

	It("has correct schema and metadata", func() {
		attrs := testDatasourceSchemaAndMeta(d, "network_public_ips")
		Expect(attrs).To(HaveKey("network_id"))
		Expect(attrs).To(HaveKey("public_ips"))
	})

	It("configures correctly", func() { testDatasourceConfigure(d) })
})
