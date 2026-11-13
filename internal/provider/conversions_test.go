package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

// helpers

func strPtr(s string) *string { return &s }

func mustStringList(vals ...string) types.List {
	elems := make([]attr.Value, len(vals))
	for i, v := range vals {
		elems[i] = types.StringValue(v)
	}
	return types.ListValueMust(types.StringType, elems)
}

var baseTime = time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
var laterTime = time.Date(2024, 1, 15, 11, 0, 0, 0, time.UTC)

// ─── networkToModel ───────────────────────────────────────────────────────────

var _ = Describe("networkToModel", func() {
	ctx := context.Background()

	It("maps all scalar fields", func() {
		n := &model.Network{
			ID:          "net-1",
			Block:       "block-1",
			Name:        "my-net",
			Description: "desc",
			Status:      model.StatusReady,
			DNSZone:     "zone.example",
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &networkResourceModel{}
		diags := networkToModel(ctx, (sdk.Client)(nil), n, m)
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("net-1"))
		Expect(m.BlockID.ValueString()).To(Equal("block-1"))
		Expect(m.Name.ValueString()).To(Equal("my-net"))
		Expect(m.Description.ValueString()).To(Equal("desc"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.DNSZone.ValueString()).To(Equal("zone.example"))
		Expect(m.CreatedAt.ValueString()).To(Equal(baseTime.Format(time.RFC3339)))
		Expect(m.UpdatedAt.ValueString()).To(Equal(laterTime.Format(time.RFC3339)))
	})

	It("sets V4Prefix when present", func() {
		n := &model.Network{V4Prefix: strPtr("10.0.0.0/24")}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, (sdk.Client)(nil), n, m)).To(BeEmpty())
		Expect(m.V4Prefix.ValueString()).To(Equal("10.0.0.0/24"))
	})

	It("sets V4Prefix to null when absent", func() {
		n := &model.Network{}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, (sdk.Client)(nil), n, m)).To(BeEmpty())
		Expect(m.V4Prefix.IsNull()).To(BeTrue())
	})

	It("sets V6Prefix when present", func() {
		n := &model.Network{V6Prefix: strPtr("fd00::/64")}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, (sdk.Client)(nil), n, m)).To(BeEmpty())
		Expect(m.V6Prefix.ValueString()).To(Equal("fd00::/64"))
	})

	It("sets V6Prefix to null when absent", func() {
		n := &model.Network{}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, (sdk.Client)(nil), n, m)).To(BeEmpty())
		Expect(m.V6Prefix.IsNull()).To(BeTrue())
	})

	It("maps ACLIds to a list, filtering out default ACLs", func() {
		// Serve individual ACL GETs: "acl-1" is a default and "acl-2" is user-managed.
		acls := map[string]model.ACL{
			"acl-1": {ID: "acl-1", Block: "block-1", Default: true},
			"acl-2": {ID: "acl-2", Block: "block-1", Default: false},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, r *http.Request) {
			acl, ok := acls[r.PathValue("id")]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			b, _ := json.Marshal(acl)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(b) //nolint:errcheck
		})
		svr := httptest.NewServer(mux)
		defer svr.Close()
		client := newClientFromURL(svr.URL)

		n := &model.Network{Block: "block-1", ACLIds: []string{"acl-1", "acl-2"}}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, client, n, m)).To(BeEmpty())
		elems := m.ACLIds.Elements()
		// Only "acl-2" (non-default) should remain.
		Expect(elems).To(HaveLen(1))
		Expect(elems[0]).To(Equal(types.StringValue("acl-2")))
	})

	It("maps empty ACLIds to an empty list", func() {
		n := &model.Network{ACLIds: nil}
		m := &networkResourceModel{}
		Expect(networkToModel(ctx, (sdk.Client)(nil), n, m)).To(BeEmpty())
		Expect(m.ACLIds.Elements()).To(BeEmpty())
	})
})

// ─── aclToModel ──────────────────────────────────────────────────────────────

var _ = Describe("aclToModel", func() {
	It("maps all fields", func() {
		a := &model.ACL{
			ID:          "acl-1",
			Block:       "block-1",
			Name:        "my-acl",
			Description: "some desc",
			Status:      model.StatusReady,
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &aclResourceModel{}
		aclToModel(a, m)
		Expect(m.ID.ValueString()).To(Equal("acl-1"))
		Expect(m.BlockID.ValueString()).To(Equal("block-1"))
		Expect(m.Name.ValueString()).To(Equal("my-acl"))
		Expect(m.Description.ValueString()).To(Equal("some desc"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.CreatedAt.ValueString()).To(Equal(baseTime.Format(time.RFC3339)))
		Expect(m.UpdatedAt.ValueString()).To(Equal(laterTime.Format(time.RFC3339)))
	})
})

// ─── aclRuleToModel ──────────────────────────────────────────────────────────

var _ = Describe("aclRuleToModel", func() {
	ctx := context.Background()

	It("maps all scalar fields", func() {
		r := &model.ACLRule{
			ID:          "rule-1",
			ACL:         "acl-1",
			Name:        "my-rule",
			Description: "my rule",
			Status:      model.StatusReady,
			Action:      model.ActionAllow,
			Protocol:    model.ProtocolTCP,
			ICMPType:    "8",
			ICMPCode:    "0",
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &aclRuleResourceModel{}
		diags := aclRuleToModel(ctx, r, m)
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("rule-1"))
		Expect(m.ACLID.ValueString()).To(Equal("acl-1"))
		Expect(m.Name.ValueString()).To(Equal("my-rule"))
		Expect(m.Description.ValueString()).To(Equal("my rule"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.Action.ValueString()).To(Equal("allow"))
		Expect(m.Protocol.ValueString()).To(Equal("tcp"))
		Expect(m.ICMPType.ValueString()).To(Equal("8"))
		Expect(m.ICMPCode.ValueString()).To(Equal("0"))
	})

	It("maps source and destination lists", func() {
		r := &model.ACLRule{
			Sources:          []model.ACLSelectorValue{model.NewACLSelector(model.NewACLSelectorIP("10.0.0.0/8"))},
			Destinations:     []model.ACLSelectorValue{model.NewACLSelector(model.NewACLSelectorIP("192.168.1.0/24"))},
			SourcePorts:      []string{"80", "443"},
			DestinationPorts: []string{"8080"},
		}
		m := &aclRuleResourceModel{}
		Expect(aclRuleToModel(ctx, r, m)).To(BeEmpty())
		Expect(m.Sources.Elements()).To(HaveLen(1))
		Expect(m.Destinations.Elements()).To(HaveLen(1))
		Expect(m.SourcePorts.Elements()).To(HaveLen(2))
		Expect(m.DestinationPorts.Elements()).To(HaveLen(1))
	})

	It("maps empty lists to empty lists", func() {
		r := &model.ACLRule{}
		m := &aclRuleResourceModel{}
		Expect(aclRuleToModel(ctx, r, m)).To(BeEmpty())
		Expect(m.Sources.Elements()).To(BeEmpty())
		Expect(m.Destinations.Elements()).To(BeEmpty())
		Expect(m.SourcePorts.Elements()).To(BeEmpty())
		Expect(m.DestinationPorts.Elements()).To(BeEmpty())
	})
})

// ─── aclRuleModelToRequest ────────────────────────────────────────────────────

var _ = Describe("aclRuleModelToRequest", func() {
	ctx := context.Background()

	It("maps all fields to the request", func() {
		m := &aclRuleResourceModel{
			ACLID:            types.StringValue("acl-1"),
			Name:             types.StringValue("my-rule"),
			Description:      types.StringValue("desc"),
			Action:           types.StringValue("allow"),
			Protocol:         types.StringValue("tcp"),
			ICMPType:         types.StringValue("8"),
			ICMPCode:         types.StringValue("0"),
			Sources:          mustStringList("10.0.0.0/8"),
			Destinations:     mustStringList("192.168.1.0/24"),
			SourcePorts:      mustStringList("80"),
			DestinationPorts: mustStringList("8080"),
		}
		req, diags := aclRuleModelToRequest(ctx, m)
		Expect(diags).To(BeEmpty())
		Expect(req.ACL).To(Equal("acl-1"))
		Expect(req.Name).To(Equal("my-rule"))
		Expect(req.Description).To(Equal("desc"))
		Expect(req.Action).To(Equal(model.ActionAllow))
		Expect(req.Protocol).To(Equal(model.ProtocolTCP))
		Expect(req.ICMPType).To(Equal("8"))
		Expect(req.ICMPCode).To(Equal("0"))
		Expect(req.Sources).To(HaveValue(Equal([]model.ACLSelectorValue{model.NewACLSelector(model.NewACLSelectorIP("10.0.0.0/8"))})))
		Expect(req.Destinations).To(HaveValue(Equal([]model.ACLSelectorValue{model.NewACLSelector(model.NewACLSelectorIP("192.168.1.0/24"))})))
		Expect(req.SourcePorts).To(HaveValue(Equal([]string{"80"})))
		Expect(req.DestinationPorts).To(HaveValue(Equal([]string{"8080"})))
	})

	It("maps null lists to nil pointers, so the field is omitted and left untouched by the API", func() {
		m := &aclRuleResourceModel{
			ACLID:            types.StringValue("acl-1"),
			Sources:          types.ListNull(types.StringType),
			Destinations:     types.ListNull(types.StringType),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
		}
		req, diags := aclRuleModelToRequest(ctx, m)
		Expect(diags).To(BeEmpty())
		Expect(req.Sources).To(BeNil())
		Expect(req.Destinations).To(BeNil())
		Expect(req.SourcePorts).To(BeNil())
		Expect(req.DestinationPorts).To(BeNil())
	})

	It("maps explicitly empty lists to a pointer to an empty slice, so the API clears the field", func() {
		m := &aclRuleResourceModel{
			ACLID:            types.StringValue("acl-1"),
			Sources:          mustStringList(),
			Destinations:     mustStringList(),
			SourcePorts:      mustStringList(),
			DestinationPorts: mustStringList(),
		}
		req, diags := aclRuleModelToRequest(ctx, m)
		Expect(diags).To(BeEmpty())
		Expect(req.Sources).To(HaveValue(BeEmpty()))
		Expect(req.Destinations).To(HaveValue(BeEmpty()))
		Expect(req.SourcePorts).To(HaveValue(BeEmpty()))
		Expect(req.DestinationPorts).To(HaveValue(BeEmpty()))
	})
})

// ─── vmToModel ────────────────────────────────────────────────────────────────

var _ = Describe("vmToModel", func() {
	It("maps all fields", func() {
		v := &model.VMDetail{
			ID:          "vm-1",
			Block:       "block-1",
			Product:     "prod-1",
			Network:     "net-1",
			Image:       "img-1",
			Name:        "my-vm",
			Description: "desc",
			DiskSize:    50,
			IPv4:        "192.168.1.10",
			IPv6:        "fd00::1",
			Status:      model.StatusReady,
			PowerState:  model.PowerStateStarted,
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &vmResourceModel{}
		vmToModel(v, m)
		Expect(m.ID.ValueString()).To(Equal("vm-1"))
		Expect(m.BlockID.ValueString()).To(Equal("block-1"))
		Expect(m.ProductID.ValueString()).To(Equal("prod-1"))
		Expect(m.NetworkID.ValueString()).To(Equal("net-1"))
		Expect(m.ImageID.ValueString()).To(Equal("img-1"))
		Expect(m.Name.ValueString()).To(Equal("my-vm"))
		Expect(m.Description.ValueString()).To(Equal("desc"))
		Expect(m.DiskSize.ValueInt64()).To(Equal(int64(50)))
		Expect(m.IPv4.ValueString()).To(Equal("192.168.1.10"))
		Expect(m.IPv6.ValueString()).To(Equal("fd00::1"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.PowerState.ValueString()).To(Equal("started"))
		Expect(m.CreatedAt.ValueString()).To(Equal(baseTime.Format(time.RFC3339)))
		Expect(m.UpdatedAt.ValueString()).To(Equal(laterTime.Format(time.RFC3339)))
	})
})

// ─── volumeToModel ────────────────────────────────────────────────────────────

var _ = Describe("volumeToModel", func() {
	It("maps all fields with VM attached", func() {
		vmID := "vm-1"
		v := &model.VolumeDetail{
			ID:          "vol-1",
			Block:       "block-1",
			Name:        "my-vol",
			Label:       "incus_my--vol",
			Description: "desc",
			Capacity:    100,
			RootDisk:    false,
			StorageType: model.StorageTypeLocal,
			Status:      model.StatusReady,
			VM:          &vmID,
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &volumeResourceModel{}
		volumeToModel(v, m)
		Expect(m.ID.ValueString()).To(Equal("vol-1"))
		Expect(m.BlockID.ValueString()).To(Equal("block-1"))
		Expect(m.Name.ValueString()).To(Equal("my-vol"))
		Expect(m.Label.ValueString()).To(Equal("incus_my--vol"))
		Expect(m.Description.ValueString()).To(Equal("desc"))
		Expect(m.Capacity.ValueInt64()).To(Equal(int64(100)))
		Expect(m.RootDisk.ValueBool()).To(BeFalse())
		Expect(m.StorageType.ValueString()).To(Equal("local"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.VMID.ValueString()).To(Equal("vm-1"))
	})

	It("sets VM to null when not attached", func() {
		v := &model.VolumeDetail{VM: nil}
		m := &volumeResourceModel{}
		volumeToModel(v, m)
		Expect(m.VMID.IsNull()).To(BeTrue())
	})

	It("sets root_disk true when root disk", func() {
		v := &model.VolumeDetail{RootDisk: true}
		m := &volumeResourceModel{}
		volumeToModel(v, m)
		Expect(m.RootDisk.ValueBool()).To(BeTrue())
	})
})

// ─── publicIPToModel ─────────────────────────────────────────────────────────

var _ = Describe("publicIPToModel", func() {
	It("maps all fields when IP and VM are present", func() {
		ip := "203.0.113.5"
		vm := "vm-1"
		p := &model.PublicIP{
			ID:        "pip-1",
			IP:        &ip,
			IPFamily:  model.IpFamilyEnum(4),
			Default:   true,
			Network:   "net-1",
			VM:        &vm,
			Status:    model.StatusReady,
			CreatedAt: baseTime,
			UpdatedAt: laterTime,
		}
		m := &publicIPResourceModel{}
		publicIPToModel(p, m)
		Expect(m.ID.ValueString()).To(Equal("pip-1"))
		Expect(m.IP.ValueString()).To(Equal("203.0.113.5"))
		Expect(m.IPFamily.ValueInt64()).To(Equal(int64(4)))
		Expect(m.Default.ValueBool()).To(BeTrue())
		Expect(m.NetworkID.ValueString()).To(Equal("net-1"))
		Expect(m.VMID.ValueString()).To(Equal("vm-1"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
	})

	It("sets IP to null when absent", func() {
		p := &model.PublicIP{IP: nil}
		m := &publicIPResourceModel{}
		publicIPToModel(p, m)
		Expect(m.IP.IsNull()).To(BeTrue())
	})

	It("sets VM to null when not attached", func() {
		p := &model.PublicIP{VM: nil}
		m := &publicIPResourceModel{}
		publicIPToModel(p, m)
		Expect(m.VMID.IsNull()).To(BeTrue())
	})
})

// ─── portForwardToModel / portForwardModelToRequest ──────────────────────────

var _ = Describe("portForwardToModel", func() {
	ctx := context.Background()

	It("maps all fields including port lists", func() {
		pf := &model.PortForward{
			ID:               "pf-1",
			Network:          "net-1",
			Name:             "my-forward",
			ListenIP:         "pip-1",
			Protocol:         model.PortForwardProtocolTCP,
			SourcePorts:      []string{"80", "443"},
			DestinationPorts: []string{"8080"},
			Target:           model.NewPortForwardTarget(model.NewPortForwardTargetIP("10.0.0.1")),
			Description:      "desc",
			Status:           model.StatusReady,
			CreatedAt:        baseTime,
			UpdatedAt:        laterTime,
		}
		m := &portForwardResourceModel{}
		diags := portForwardToModel(ctx, pf, m)
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("pf-1"))
		Expect(m.NetworkID.ValueString()).To(Equal("net-1"))
		Expect(m.Name.ValueString()).To(Equal("my-forward"))
		Expect(m.ListenerID.ValueString()).To(Equal("pip-1"))
		Expect(m.Protocol.ValueString()).To(Equal("tcp"))
		Expect(m.Target.ValueString()).To(Equal("10.0.0.1"))
		Expect(m.Description.ValueString()).To(Equal("desc"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.SourcePorts.Elements()).To(HaveLen(2))
		Expect(m.DestinationPorts.Elements()).To(HaveLen(1))
	})

	It("maps empty port lists", func() {
		pf := &model.PortForward{}
		m := &portForwardResourceModel{}
		Expect(portForwardToModel(ctx, pf, m)).To(BeEmpty())
		Expect(m.SourcePorts.Elements()).To(BeEmpty())
		Expect(m.DestinationPorts.Elements()).To(BeEmpty())
	})
})

var _ = Describe("portForwardModelToRequest", func() {
	ctx := context.Background()

	It("maps all fields to the request", func() {
		m := &portForwardResourceModel{
			NetworkID:        types.StringValue("net-1"),
			Name:             types.StringValue("my-forward"),
			ListenerID:       types.StringValue("pip-1"),
			Protocol:         types.StringValue("tcp"),
			SourcePorts:      mustStringList("80"),
			DestinationPorts: mustStringList("8080"),
			Target:           types.StringValue("10.0.0.1"),
			Description:      types.StringValue("desc"),
		}
		req, diags := portForwardModelToRequest(ctx, m)
		Expect(diags).To(BeEmpty())
		Expect(req.Network).To(Equal("net-1"))
		Expect(req.Name).To(Equal("my-forward"))
		Expect(req.ListenIP).To(Equal("pip-1"))
		Expect(req.Protocol).To(Equal(model.PortForwardProtocolTCP))
		Expect(req.SourcePorts).To(Equal([]string{"80"}))
		Expect(req.DestinationPorts).To(Equal([]string{"8080"}))
		Expect(req.Target).To(Equal(model.NewPortForwardTarget(model.NewPortForwardTargetIP("10.0.0.1"))))
		Expect(req.Description).To(Equal("desc"))
	})

	It("maps null port lists to nil slices", func() {
		m := &portForwardResourceModel{
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
		}
		req, diags := portForwardModelToRequest(ctx, m)
		Expect(diags).To(BeEmpty())
		Expect(req.SourcePorts).To(BeNil())
		Expect(req.DestinationPorts).To(BeNil())
	})
})

// ─── snapshotToModel ─────────────────────────────────────────────────────────

var _ = Describe("snapshotToModel", func() {
	It("maps all fields", func() {
		s := &model.Snapshot{
			ID:        "snap-1",
			VM:        "vm-1",
			Name:      "my-snap",
			Status:    model.StatusReady,
			CreatedAt: baseTime,
			UpdatedAt: laterTime,
		}
		m := &snapshotResourceModel{}
		snapshotToModel(s, m)
		Expect(m.ID.ValueString()).To(Equal("snap-1"))
		Expect(m.VMID.ValueString()).To(Equal("vm-1"))
		Expect(m.Name.ValueString()).To(Equal("my-snap"))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.CreatedAt.ValueString()).To(Equal(baseTime.Format(time.RFC3339)))
		Expect(m.UpdatedAt.ValueString()).To(Equal(laterTime.Format(time.RFC3339)))
	})
})

// ─── templateToModel ─────────────────────────────────────────────────────────

var _ = Describe("templateToModel", func() {
	It("maps all fields with description", func() {
		desc := "my description"
		t := &model.Template{
			ID:          "tmpl-1",
			Name:        "my-tmpl",
			Block:       "block-1",
			Image:       "img-1",
			DiskSize:    50,
			Status:      model.StatusReady,
			Description: &desc,
			CreatedAt:   baseTime,
			UpdatedAt:   laterTime,
		}
		m := &templateResourceModel{}
		templateToModel(t, m)
		Expect(m.ID.ValueString()).To(Equal("tmpl-1"))
		Expect(m.Name.ValueString()).To(Equal("my-tmpl"))
		Expect(m.BlockID.ValueString()).To(Equal("block-1"))
		Expect(m.ImageID.ValueString()).To(Equal("img-1"))
		Expect(m.DiskSize.ValueInt64()).To(Equal(int64(50)))
		Expect(m.Status.ValueString()).To(Equal("ready"))
		Expect(m.Description.ValueString()).To(Equal("my description"))
	})

	It("sets description to null when absent", func() {
		t := &model.Template{Description: nil}
		m := &templateResourceModel{}
		templateToModel(t, m)
		Expect(m.Description.IsNull()).To(BeTrue())
	})
})

// ─── productAPIToModel ───────────────────────────────────────────────────────

var _ = Describe("productAPIToModel", func() {
	ctx := context.Background()

	It("maps all fields with product_data", func() {
		p := productBase{
			ID:                  "prod-1",
			Name:                "Standard",
			Description:         "A standard product",
			Unit:                "minutes",
			Weight:              10,
			MicroCreditsPerUnit: 500,
			Active:              true,
			BlockIds:            []string{"block-1", "block-2"},
		}
		m, diags := productAPIToModel(ctx, p, model.KindVM, map[string]any{"cpu_count": 4, "ram_size": 8})
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("prod-1"))
		Expect(m.Name.ValueString()).To(Equal("Standard"))
		Expect(m.Description.ValueString()).To(Equal("A standard product"))
		Expect(m.Kind.ValueString()).To(Equal("vm"))
		Expect(m.Unit.ValueString()).To(Equal("minutes"))
		Expect(m.Weight.ValueInt64()).To(Equal(int64(10)))
		Expect(m.MicroCreditsPerUnit.ValueInt64()).To(Equal(int64(500)))
		Expect(m.Active.ValueBool()).To(BeTrue())
		Expect(m.BlockIds.Elements()).To(HaveLen(2))
		Expect(m.ProductData.ValueString()).To(MatchJSON(`{"cpu_count":4,"ram_size":8}`))
	})

	It("maps empty product_data to empty string", func() {
		m, diags := productAPIToModel(ctx, productBase{}, model.KindIP, nil)
		Expect(diags).To(BeEmpty())
		Expect(m.ProductData.ValueString()).To(Equal(""))
	})

	It("maps empty block_ids to empty list", func() {
		m, diags := productAPIToModel(ctx, productBase{}, model.KindVolume, nil)
		Expect(diags).To(BeEmpty())
		Expect(m.BlockIds.Elements()).To(BeEmpty())
	})

	It("maps active=false correctly", func() {
		m, diags := productAPIToModel(ctx, productBase{Active: false}, model.KindLoadBalancer, nil)
		Expect(diags).To(BeEmpty())
		Expect(m.Active.ValueBool()).To(BeFalse())
	})
})

// ─── typed compute product conversions ───────────────────────────────────────

var _ = Describe("typed compute product conversions", func() {
	ctx := context.Background()

	It("maps VM product fields", func() {
		m, diags := vmProductAPIToModel(ctx, &model.VMProduct{
			ID: "vm-prod-1", Name: "d4", Active: true, BlockIds: []string{"block-1"},
			Unit: model.UnitMinutes, Weight: 3, MicroCreditsPerUnit: 42,
			Architecture: model.ArchitectureAmd64, Category: model.VMProductCategoryStandard,
			CPUCount: 4, RAMSize: 8192, NICSpeed: 1000,
		})
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("vm-prod-1"))
		Expect(m.Unit.ValueString()).To(Equal("minutes"))
		Expect(m.Architecture.ValueString()).To(Equal("amd64"))
		Expect(m.Category.ValueString()).To(Equal("standard"))
		Expect(m.CPUCount.ValueInt64()).To(Equal(int64(4)))
		Expect(m.RAMSize.ValueInt64()).To(Equal(int64(8192)))
		Expect(m.NICSpeed.ValueInt64()).To(Equal(int64(1000)))
		Expect(m.BlockIds.Elements()).To(HaveLen(1))
	})

	It("maps volume product fields", func() {
		m, diags := volumeProductAPIToModel(ctx, &model.VolumeProduct{
			ID: "vol-prod-1", StorageType: model.StorageTypeLocal, IOPSLimitRead: 5000, IOPSLimitWrite: 4000,
		})
		Expect(diags).To(BeEmpty())
		Expect(m.StorageType.ValueString()).To(Equal("local"))
		Expect(m.IOPSLimitRead.ValueInt64()).To(Equal(int64(5000)))
		Expect(m.IOPSLimitWrite.ValueInt64()).To(Equal(int64(4000)))
		Expect(m.BlockIds.Elements()).To(BeEmpty())
	})

	It("maps public IP product fields", func() {
		m, diags := publicIPProductAPIToModel(ctx, &model.PublicIPProduct{ID: "ip-prod-1", IPFamily: model.IpFamily6})
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("ip-prod-1"))
		Expect(m.IPFamily.ValueInt64()).To(Equal(int64(6)))
	})

	It("maps load balancer product fields", func() {
		m, diags := loadBalancerProductAPIToModel(ctx, &model.LoadBalancerProduct{ID: "lb-prod-1", Name: "lb", IPFamily: model.IpFamily4})
		Expect(diags).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal("lb-prod-1"))
		Expect(m.Name.ValueString()).To(Equal("lb"))
		Expect(m.IPFamily.ValueInt64()).To(Equal(int64(4)))
	})
})

// ─── objectStorageDistrictAPIToModel ─────────────────────────────────────────

var _ = Describe("objectStorageDistrictAPIToModel", func() {
	It("maps all fields", func() {
		d := &osmodel.District{
			ID:              "dist-1",
			RegionID:        "region-1",
			Slug:            "at-vie-1",
			BlockStorageURL: "https://s3.example.com",
		}
		m := objectStorageDistrictAPIToModel(d)
		Expect(m.ID.ValueString()).To(Equal("dist-1"))
		Expect(m.RegionID.ValueString()).To(Equal("region-1"))
		Expect(m.Slug.ValueString()).To(Equal("at-vie-1"))
		Expect(m.BlockStorageURL.ValueString()).To(Equal("https://s3.example.com"))
	})
})

var _ = Describe("selector string conversions", func() {
	It("round-trips ip, vm and group selectors", func() {
		for _, s := range []string{"10.0.0.0/8", "@abc", "+xyz"} {
			out, err := aclSelectorToString(stringToACLSelector(s))
			Expect(err).NotTo(HaveOccurred())
			Expect(out).To(Equal(s))
		}
	})

	It("round-trips port forward targets", func() {
		for _, s := range []string{"10.0.0.1", "@abc"} {
			out, err := portForwardTargetToString(stringToPortForwardTarget(s))
			Expect(err).NotTo(HaveOccurred())
			Expect(out).To(Equal(s))
		}
	})

	It("rejects unknown selector types", func() {
		_, err := aclSelectorToString(model.NewACLSelector(model.ACLSelectorUnknown{Fields: map[string]any{"type": "x"}}))
		Expect(err).To(HaveOccurred())
	})
})
