package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	eoscloud "go.eoscloud.io/go-eoscloud/eoscloud"
	commonmodel "go.eoscloud.io/go-eoscloud/eoscloud/common/model"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
	"go.eoscloud.io/go-eoscloud/pkg/auth"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

// ─── shared test helpers ──────────────────────────────────────────────────────

// testRealmJWT is an unsigned JWT with eos.realm = "test-realm".
// ExtractClaims uses ParseUnverified so no real signature is needed.
const testRealmJWT = "eyJhbGciOiAibm9uZSIsICJ0eXAiOiAiSldUIn0.eyJlb3MiOiB7InJlYWxtIjogInRlc3QtcmVhbG0ifSwgImV4cCI6IDk5OTk5OTk5OTl9."

// testAuthServer spins up a minimal OAuth2 token endpoint that always returns
// testRealmJWT. It must be closed by the caller.
func testAuthServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600}`, testRealmJWT) //nolint:errcheck
	}))
}

// testClientRegistry tracks auth servers started by newClientFromURL so they
// can be closed at suite teardown.
var testClientRegistry = struct {
	mu      sync.Mutex
	servers []*httptest.Server
}{}

// newClientFromURL returns an sdk.Client backed by an eoscloud.Client that
// resolves realm = "test-realm" from a JWT issued by an in-process auth server,
// so all URL path parameters (including {realm_id}) are substituted correctly.
func newClientFromURL(serverURL string) sdk.Client {
	authSrv := testAuthServer()
	testClientRegistry.mu.Lock()
	testClientRegistry.servers = append(testClientRegistry.servers, authSrv)
	testClientRegistry.mu.Unlock()

	return sdk.Wrap(eoscloud.NewClient(
		api.WithBaseURL(serverURL),
		api.WithClientCredentialsFlow(
			context.Background(),
			"test-client-id", "test-client-secret",
			auth.WithClientCredentialsAuthBaseURL(authSrv.URL),
			auth.WithClientCredentialsFallbackTokenStoreDir(GinkgoT().TempDir()),
			auth.WithClientCredentialsKeyringServiceName("terraform-provider-eoscloud-test"),
		),
	))
}

func respondJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func resourceSchema(ctx context.Context, r resource.Resource) resource.SchemaResponse {
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	return sch
}

func datasourceSchema(ctx context.Context, d datasource.DataSource) datasource.SchemaResponse {
	var sch datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &sch)
	return sch
}

func makePlan(ctx context.Context, sch resource.SchemaResponse, val any) tfsdk.Plan {
	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, val) //nolint:errcheck
	return plan
}

func makeState(ctx context.Context, sch resource.SchemaResponse, val any) tfsdk.State {
	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, val) //nolint:errcheck
	return state
}

// makeDatasourceConfig builds a tfsdk.Config by using Plan.Set() as a proxy
// (tfsdk.Config has no Set method; Plan shares the same underlying data format).
func makeDatasourceConfig(ctx context.Context, sch datasource.SchemaResponse, val any) tfsdk.Config {
	tmp := tfsdk.Plan{Schema: sch.Schema}
	tmp.Set(ctx, val) //nolint:errcheck
	return tfsdk.Config{Schema: sch.Schema, Raw: tmp.Raw}
}

// ─── shared fixtures ──────────────────────────────────────────────────────────

var (
	fixedTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	fixedNetwork = model.Network{
		ID: "net-1", Block: "block-1", Name: "test-net",
		Status: model.StatusReady, DNSZone: "test.example.com",
		CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedACL = model.ACL{
		ID: "acl-1", Block: "block-1", Name: "test-acl",
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedVMGroup = model.VMGroup{
		ID: "grp-1", Name: "test-group", DistrictID: "district-1", VMIds: []string{"vm-1", "vm-2"},
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedPeeringGroup = model.PeeringGroup{
		ID: "npeer-1", Name: "test-peering-group", Description: strPtr("test group"),
		DistrictID: "district-1", NetworkIds: []string{"net-1", "net-2"},
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedACLRule = model.ACLRule{
		ID: "rule-1", ACL: "acl-1", Status: model.StatusReady,
		Action: model.ActionAllow, Protocol: model.ProtocolTCP,
		CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedVM = model.VMDetail{
		ID: "vm-1", Block: "block-1", Product: "prod-1", Network: "net-1",
		Image: "img-1", Name: "test-vm", DiskSize: 20,
		Status: model.StatusReady, PowerState: model.PowerStateStarted,
		CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedVolume = model.VolumeDetail{
		ID: "vol-1", Block: "block-1", Name: "test-vol", Capacity: 50,
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedPublicIP = model.PublicIP{
		ID: "pip-1", IPFamily: 4, Network: "net-1",
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedPortForward = model.PortForward{
		ID: "pf-1", Network: "net-1", ListenIP: "pip-1",
		Protocol: model.PortForwardProtocolTCP, Target: model.NewPortForwardTarget(model.NewPortForwardTargetIP("10.0.0.1")),
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedLoadBalancer = model.LoadBalancer{
		ID: "lb-1", Name: "test-lb", Listener: "pip-1",
		Protocol: model.LoadBalancerProtocolTCP, SourcePorts: []string{"80"},
		DestinationPorts: []string{"8080"}, DistrictID: "district-1",
		TargetGroupID: "tg-1", ProductID: "prod-1",
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedSnapshot = model.Snapshot{
		ID: "snap-1", VM: "vm-1", Name: "test-snap",
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}

	fixedTemplate = model.Template{
		ID: "tmpl-1", Block: "block-1", Image: "img-1",
		Name: "test-tmpl", DiskSize: 20,
		Status: model.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
	}
)

// ─── networkResource ──────────────────────────────────────────────────────────

var _ = Describe("networkResource CRUD", func() {
	var (
		ctx            context.Context
		svr            *httptest.Server
		r              *networkResource
		sch            resource.SchemaResponse
		nj             []byte
		networkDeleted bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		networkDeleted = false

		nj, _ = json.Marshal(fixedNetwork)
		// empty ACL list — no default ACLs in the base test fixtures
		emptyACLPage, _ := json.Marshal(api.Page[model.ACL]{Results: []model.ACL{}})
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/networks/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(nj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if networkDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(nj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(nj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			networkDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})
		// networkToModel fetches the block's ACL list to filter out default ACLs.
		mux.HandleFunc("GET /v1/test-realm/acls/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(emptyACLPage) //nolint:errcheck
		})

		svr = httptest.NewServer(mux)
		r = NewNetworkResource().(*networkResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() {
		svr.Close()
		overridePollInterval = 0
	})

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &networkResourceModel{
			BlockID: types.StringValue("block-1"), Name: types.StringValue("test-net"),
			Description: types.StringNull(), V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds: types.ListNull(types.StringType),
			ID:     types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read removes resource when not found", func() {
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewNetworkResource().(*networkResource)
		r2.client = newClientFromURL(svr2.URL)

		state := makeState(ctx, sch, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r2.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(resp.State.Raw.IsNull()).To(BeTrue())
	})

	It("Update stores updated state", func() {
		m := &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringValue("block-1"),
			Name: types.StringValue("test-net"), Description: types.StringNull(),
			Status: types.StringValue("ready"), DNSZone: types.StringValue("test.example.com"),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		state := makeState(ctx, sch, &networkResourceModel{
			ID: types.StringNull(), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.ImportStateResponse{State: state}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "net-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read filters default ACLs from acl_ids", func() {
		// Network has two ACL IDs: one default (platform-injected), one user-managed.
		netWithACLs := fixedNetwork
		netWithACLs.ACLIds = []string{"default-id", "user-id"}
		netJ, _ := json.Marshal(netWithACLs)

		// Individual ACL GETs: default-id (Default=true) and user-id (Default=false).
		aclFixtures := map[string]model.ACL{
			"default-id": {ID: "default-id", Block: "block-1", Name: "default-acl", Default: true},
			"user-id":    {ID: "user-id", Block: "block-1", Name: "user-acl", Default: false},
		}

		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, json.RawMessage(netJ))
		})
		mux2.HandleFunc("GET /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, r *http.Request) {
			acl, ok := aclFixtures[r.PathValue("id")]
			if !ok {
				respondJSON(w, http.StatusNotFound, nil)
				return
			}
			b, _ := json.Marshal(acl)
			respondJSON(w, http.StatusOK, json.RawMessage(b))
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewNetworkResource().(*networkResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		state := makeState(ctx, sch2, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(), DNSZone: types.StringNull(),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    types.ListNull(types.StringType),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch2.Schema}}
		r2.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		// Only the non-default ACL should be in state.
		var got networkResourceModel
		resp.State.Get(ctx, &got) //nolint:errcheck
		elems := got.ACLIds.Elements()
		Expect(elems).To(HaveLen(1))
		Expect(elems[0]).To(Equal(types.StringValue("user-id")))
	})

	It("Update re-attaches the default ACL even though it's absent from the plan", func() {
		// The network is currently attached to a default ACL and a user ACL.
		netWithACLs := fixedNetwork
		netWithACLs.ACLIds = []string{"default-id", "user-id"}
		netJ, _ := json.Marshal(netWithACLs)

		aclFixtures := map[string]model.ACL{
			"default-id": {ID: "default-id", Block: "block-1", Name: "default-acl", Default: true},
			"user-id":    {ID: "user-id", Block: "block-1", Name: "user-acl", Default: false},
		}

		var patchBody []byte
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, json.RawMessage(netJ))
		})
		mux2.HandleFunc("GET /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, r *http.Request) {
			acl, ok := aclFixtures[r.PathValue("id")]
			if !ok {
				respondJSON(w, http.StatusNotFound, nil)
				return
			}
			b, _ := json.Marshal(acl)
			respondJSON(w, http.StatusOK, json.RawMessage(b))
		})
		mux2.HandleFunc("PATCH /v1/test-realm/networks/{id}/", func(w http.ResponseWriter, req *http.Request) {
			patchBody, _ = io.ReadAll(req.Body)
			respondJSON(w, http.StatusOK, json.RawMessage(netJ))
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewNetworkResource().(*networkResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		// The user's plan only lists the non-default ACL (the default was
		// filtered out of state by Read), plus a brand-new ACL to attach.
		state := makeState(ctx, sch2, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringValue("block-1"),
			Name: types.StringValue("test-net"), Description: types.StringNull(),
			Status: types.StringValue("ready"), DNSZone: types.StringValue("test.example.com"),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    mustStringList("user-id"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"), UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		})
		plan := makePlan(ctx, sch2, &networkResourceModel{
			ID: types.StringValue("net-1"), BlockID: types.StringValue("block-1"),
			Name: types.StringValue("test-net"), Description: types.StringNull(),
			Status: types.StringValue("ready"), DNSZone: types.StringValue("test.example.com"),
			V4Prefix: types.StringNull(), V6Prefix: types.StringNull(),
			ACLIds:    mustStringList("user-id", "new-acl"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"), UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		})
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch2.Schema}}
		r2.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var sentReq model.PatchedNetworkRequest
		Expect(json.Unmarshal(patchBody, &sentReq)).To(Succeed())
		Expect(sentReq.ACLIds).To(ConsistOf("default-id", "user-id", "new-acl"))
	})
})

// ─── aclResource ─────────────────────────────────────────────────────────────

var _ = Describe("aclResource CRUD", func() {
	var (
		ctx        context.Context
		svr        *httptest.Server
		r          *aclResource
		sch        resource.SchemaResponse
		aclDeleted bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		aclDeleted = false

		aj, _ := json.Marshal(fixedACL)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/acls/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(aj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if aclDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(aj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(aj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			aclDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewACLResource().(*aclResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullACLState := func(id string) *aclResourceModel {
		return &aclResourceModel{
			ID: types.StringValue(id), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &aclResourceModel{
			BlockID: types.StringValue("block-1"), Name: types.StringValue("test-acl"),
			Description: types.StringNull(),
			ID:          types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullACLState("acl-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		m := &aclResourceModel{
			ID: types.StringValue("acl-1"), BlockID: types.StringValue("block-1"),
			Name: types.StringValue("test-acl"), Description: types.StringNull(),
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullACLState("acl-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullACLState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "acl-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── vmGroupResource ─────────────────────────────────────────────────────────

var _ = Describe("vmGroupResource CRUD", func() {
	var (
		ctx            context.Context
		svr            *httptest.Server
		r              *vmGroupResource
		sch            resource.SchemaResponse
		vmGroupDeleted bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		vmGroupDeleted = false

		gj, _ := json.Marshal(fixedVMGroup)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/vm-groups/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/vm-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if vmGroupDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/vm-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/vm-groups/{id}/:add-member", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/vm-groups/{id}/:remove-member", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/vm-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			vmGroupDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewVMGroupResource().(*vmGroupResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullVMGroupState := func(id string) *vmGroupResourceModel {
		return &vmGroupResourceModel{
			ID: types.StringValue(id), Name: types.StringNull(),
			Description: types.StringNull(), DistrictID: types.StringNull(),
			VMIds:     types.ListNull(types.StringType),
			Status:    types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		vmIDs, _ := stringsToList(ctx, []string{"vm-1", "vm-2"})
		plan := makePlan(ctx, sch, &vmGroupResourceModel{
			Name: types.StringValue("test-group"), Description: types.StringNull(),
			DistrictID: types.StringValue("district-1"),
			VMIds:      vmIDs,
			ID:         types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullVMGroupState("grp-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read removes state when not found", func() {
		vmGroupDeleted = true
		state := makeState(ctx, sch, nullVMGroupState("grp-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		vmIDs, _ := stringsToList(ctx, []string{"vm-1", "vm-2"})
		m := &vmGroupResourceModel{
			ID: types.StringValue("grp-1"), Name: types.StringValue("test-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			VMIds:     vmIDs,
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update adds and removes members", func() {
		stateVMIDs, _ := stringsToList(ctx, []string{"vm-1", "vm-2"})
		stateModel := &vmGroupResourceModel{
			ID: types.StringValue("grp-1"), Name: types.StringValue("test-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			VMIds:     stateVMIDs,
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		}
		planVMIDs, _ := stringsToList(ctx, []string{"vm-2", "vm-3"})
		planModel := &vmGroupResourceModel{
			ID: types.StringValue("grp-1"), Name: types.StringValue("test-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			VMIds:     planVMIDs,
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt: types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, planModel)
		state := makeState(ctx, sch, stateModel)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullVMGroupState("grp-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullVMGroupState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "grp-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── peeringGroupResource ────────────────────────────────────────────────────

var _ = Describe("peeringGroupResource CRUD", func() {
	var (
		ctx                 context.Context
		svr                 *httptest.Server
		r                   *peeringGroupResource
		sch                 resource.SchemaResponse
		peeringGroupDeleted bool
		createBody          map[string]any
		addMemberCalls      int
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		peeringGroupDeleted = false
		createBody = nil
		addMemberCalls = 0

		gj, _ := json.Marshal(fixedPeeringGroup)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/peering-groups/", func(w http.ResponseWriter, req *http.Request) {
			json.NewDecoder(req.Body).Decode(&createBody) //nolint:errcheck
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if peeringGroupDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/peering-groups/{id}/:add-member", func(w http.ResponseWriter, _ *http.Request) {
			addMemberCalls++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/peering-groups/{id}/:remove-member", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(gj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			peeringGroupDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewPeeringGroupResource().(*peeringGroupResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullPeeringGroupState := func(id string) *peeringGroupResourceModel {
		return &peeringGroupResourceModel{
			ID: types.StringValue(id), Name: types.StringNull(),
			Description: types.StringNull(), DistrictID: types.StringNull(),
			NetworkIds: types.SetNull(types.StringType),
			Status:     types.StringNull(),
			CreatedAt:  types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		networkIDs, _ := stringsToSet(ctx, []string{"net-1", "net-2"})
		plan := makePlan(ctx, sch, &peeringGroupResourceModel{
			Name: types.StringValue("test-peering-group"), Description: types.StringNull(),
			DistrictID: types.StringValue("district-1"),
			NetworkIds: networkIDs,
			ID:         types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(createBody).To(HaveKeyWithValue("network_ids", ConsistOf("net-1", "net-2")))
		Expect(addMemberCalls).To(BeZero())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullPeeringGroupState("npeer-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read removes state when not found", func() {
		peeringGroupDeleted = true
		state := makeState(ctx, sch, nullPeeringGroupState("npeer-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		networkIDs, _ := stringsToSet(ctx, []string{"net-1", "net-2"})
		m := &peeringGroupResourceModel{
			ID: types.StringValue("npeer-1"), Name: types.StringValue("test-peering-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			NetworkIds: networkIDs,
			Status:     types.StringValue("ready"),
			CreatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update adds and removes members", func() {
		stateNetworkIDs, _ := stringsToSet(ctx, []string{"net-1", "net-2"})
		stateModel := &peeringGroupResourceModel{
			ID: types.StringValue("npeer-1"), Name: types.StringValue("test-peering-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			NetworkIds: stateNetworkIDs,
			Status:     types.StringValue("ready"),
			CreatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
		}
		planNetworkIDs, _ := stringsToSet(ctx, []string{"net-2", "net-3"})
		planModel := &peeringGroupResourceModel{
			ID: types.StringValue("npeer-1"), Name: types.StringValue("test-peering-group"),
			Description: types.StringNull(), DistrictID: types.StringValue("district-1"),
			NetworkIds: planNetworkIDs,
			Status:     types.StringValue("ready"),
			CreatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
			UpdatedAt:  types.StringValue("2024-01-01T00:00:00Z"),
		}
		plan := makePlan(ctx, sch, planModel)
		state := makeState(ctx, sch, stateModel)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullPeeringGroupState("npeer-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Create accepts members returned in a different order than planned", func() {
		reordered := fixedPeeringGroup
		reordered.NetworkIds = []string{"net-2", "net-1"}
		rj, _ := json.Marshal(reordered)
		mux2 := http.NewServeMux()
		mux2.HandleFunc("POST /v1/test-realm/peering-groups/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusCreated, json.RawMessage(rj))
		})
		mux2.HandleFunc("GET /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, json.RawMessage(rj))
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewPeeringGroupResource().(*peeringGroupResource)
		r2.client = newClientFromURL(svr2.URL)

		networkIDs, _ := stringsToSet(ctx, []string{"net-1", "net-2"})
		plan := makePlan(ctx, sch, &peeringGroupResourceModel{
			Name: types.StringValue("test-peering-group"), Description: types.StringNull(),
			DistrictID: types.StringValue("district-1"),
			NetworkIds: networkIDs,
			ID:         types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r2.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var got peeringGroupResourceModel
		resp.State.Get(ctx, &got) //nolint:errcheck
		Expect(got.NetworkIds.Equal(networkIDs)).To(BeTrue())
	})

	Describe("Delete with member networks", func() {
		var (
			members       []string
			removed       []string
			deleteRefused bool
			r2            *peeringGroupResource
			svr2          *httptest.Server
		)

		BeforeEach(func() {
			members = []string{"net-1", "net-2"}
			removed = nil
			deleteRefused = false
			deleted := false

			current := func() []byte {
				g := fixedPeeringGroup
				g.NetworkIds = members
				b, _ := json.Marshal(g)
				return b
			}
			mux2 := http.NewServeMux()
			mux2.HandleFunc("GET /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
				if deleted {
					respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
					return
				}
				respondJSON(w, http.StatusOK, json.RawMessage(current()))
			})
			mux2.HandleFunc("POST /v1/test-realm/peering-groups/{id}/:remove-member", func(w http.ResponseWriter, req *http.Request) {
				var body model.PeeringGroupMemberRequest
				json.NewDecoder(req.Body).Decode(&body) //nolint:errcheck
				removed = append(removed, body.Network)
				var rest []string
				for _, m := range members {
					if m != body.Network {
						rest = append(rest, m)
					}
				}
				members = rest
				respondJSON(w, http.StatusOK, json.RawMessage(current()))
			})
			// Mirror the API: a group that still has members cannot be deleted.
			mux2.HandleFunc("DELETE /v1/test-realm/peering-groups/{id}/", func(w http.ResponseWriter, _ *http.Request) {
				if len(members) > 0 {
					deleteRefused = true
					respondJSON(w, http.StatusConflict, commonmodel.APIError{Type: "conflict"})
					return
				}
				deleted = true
				w.WriteHeader(http.StatusNoContent)
			})
			svr2 = httptest.NewServer(mux2)
			r2 = NewPeeringGroupResource().(*peeringGroupResource)
			r2.client = newClientFromURL(svr2.URL)
		})

		AfterEach(func() { svr2.Close() })

		It("removes all live members before deleting", func() {
			// State only knows net-1; net-2 was added outside Terraform.
			stateModel := nullPeeringGroupState("npeer-1")
			stateModel.NetworkIds, _ = stringsToSet(ctx, []string{"net-1"})
			resp := &resource.DeleteResponse{}
			r2.Delete(ctx, resource.DeleteRequest{State: makeState(ctx, sch, stateModel)}, resp)
			Expect(resp.Diagnostics).To(BeEmpty())
			Expect(removed).To(ConsistOf("net-1", "net-2"))
			Expect(deleteRefused).To(BeFalse())
		})

		It("deletes directly when the group has no members", func() {
			members = nil
			resp := &resource.DeleteResponse{}
			r2.Delete(ctx, resource.DeleteRequest{State: makeState(ctx, sch, nullPeeringGroupState("npeer-1"))}, resp)
			Expect(resp.Diagnostics).To(BeEmpty())
			Expect(removed).To(BeEmpty())
		})
	})

	It("Delete is a no-op when the group is already gone", func() {
		peeringGroupDeleted = true
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: makeState(ctx, sch, nullPeeringGroupState("npeer-1"))}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullPeeringGroupState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "npeer-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── aclRuleResource ─────────────────────────────────────────────────────────

var _ = Describe("aclRuleResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *aclRuleResource
		sch resource.SchemaResponse

		ruleDeleted bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		ruleDeleted = false
		rj, _ := json.Marshal(fixedACLRule)
		aj, _ := json.Marshal(fixedACL)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/acls/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(aj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/acl-rules/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(rj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/acl-rules/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if ruleDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(rj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/acl-rules/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(rj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/acl-rules/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			ruleDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewACLRuleResource().(*aclRuleResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullRuleState := func(id string) *aclRuleResourceModel {
		return &aclRuleResourceModel{
			ID: types.StringValue(id), ACLID: types.StringNull(), Description: types.StringNull(),
			Status: types.StringNull(), Action: types.StringNull(), Protocol: types.StringNull(),
			Sources:          types.ListNull(types.StringType),
			Destinations:     types.ListNull(types.StringType),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
			ICMPType:         types.StringNull(), ICMPCode: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &aclRuleResourceModel{
			ACLID: types.StringValue("acl-1"), Action: types.StringValue("allow"),
			Protocol:         types.StringValue("tcp"),
			Sources:          types.ListNull(types.StringType),
			Destinations:     types.ListNull(types.StringType),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
			ICMPType:         types.StringNull(), ICMPCode: types.StringNull(),
			Description: types.StringNull(),
			ID:          types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullRuleState("rule-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		m := nullRuleState("rule-1")
		m.ACLID = types.StringValue("acl-1")
		m.Action = types.StringValue("allow")
		m.Protocol = types.StringValue("tcp")
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullRuleState("rule-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullRuleState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "rule-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── vmResource ──────────────────────────────────────────────────────────────

var _ = Describe("vmResource CRUD", func() {
	var (
		ctx        context.Context
		svr        *httptest.Server
		r          *vmResource
		sch        resource.SchemaResponse
		vmDeleted  bool
		createBody []byte
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		vmDeleted = false
		createBody = nil

		stoppedVM := fixedVM
		stoppedVM.PowerState = model.PowerStateStopped
		vj, _ := json.Marshal(stoppedVM)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/vms/", func(w http.ResponseWriter, req *http.Request) {
			createBody, _ = io.ReadAll(req.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if vmDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			vmDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewVMResource().(*vmResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullVMState := func(id string) *vmResourceModel {
		return &vmResourceModel{
			ID: types.StringValue(id), BlockID: types.StringNull(), ProductID: types.StringNull(),
			NetworkID: types.StringNull(), ImageID: types.StringNull(), TemplateID: types.StringNull(),
			Name: types.StringNull(), Description: types.StringNull(), DiskSize: types.Int64Null(),
			UserData: types.StringNull(),
			IPv4:     types.StringNull(), IPv6: types.StringNull(), Status: types.StringNull(),
			PowerState: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &vmResourceModel{
			BlockID: types.StringValue("block-1"), ProductID: types.StringValue("prod-1"),
			NetworkID: types.StringValue("net-1"), ImageID: types.StringValue("img-1"),
			TemplateID: types.StringNull(), Name: types.StringValue("test-vm"),
			Description: types.StringNull(), DiskSize: types.Int64Value(20),
			UserData: types.StringValue("#cloud-config\nruncmd:\n  - echo hi\n"),
			ID:       types.StringNull(), IPv4: types.StringNull(), IPv6: types.StringNull(),
			Status: types.StringNull(), PowerState: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		// user_data must reach the API base64-encoded.
		var sent map[string]any
		Expect(json.Unmarshal(createBody, &sent)).To(Succeed())
		Expect(sent["user_data"]).To(Equal(
			base64.StdEncoding.EncodeToString([]byte("#cloud-config\nruncmd:\n  - echo hi\n"))))
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullVMState("vm-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		m := nullVMState("vm-1")
		m.NetworkID = types.StringValue("net-1")
		m.Description = types.StringNull()
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullVMState("vm-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete force-stops running VM then deletes", func() {
		runningVM := fixedVM
		runningVM.PowerState = model.PowerStateStarted
		runningJ, _ := json.Marshal(runningVM)
		stoppedVM := fixedVM
		stoppedVM.PowerState = model.PowerStateStopped
		stoppedJ, _ := json.Marshal(stoppedVM)

		var forcedOff, deleted2 bool
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if deleted2 {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if forcedOff {
				w.Write(stoppedJ) //nolint:errcheck
			} else {
				w.Write(runningJ) //nolint:errcheck
			}
		})
		mux2.HandleFunc("POST /v1/test-realm/vms/{id}/:force-power-off", func(w http.ResponseWriter, _ *http.Request) {
			forcedOff = true
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			w.Write(stoppedJ) //nolint:errcheck
		})
		mux2.HandleFunc("DELETE /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			deleted2 = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewVMResource().(*vmResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		state := makeState(ctx, sch2, nullVMState("vm-1"))
		resp := &resource.DeleteResponse{}
		r2.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(forcedOff).To(BeTrue())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullVMState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "vm-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── volumeResource ───────────────────────────────────────────────────────────

var _ = Describe("volumeResource CRUD", func() {
	var (
		ctx                     context.Context
		svr                     *httptest.Server
		r                       *volumeResource
		sch                     resource.SchemaResponse
		volumeDeleted           bool
		volumeCreateStorageType string
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		volumeDeleted = false
		volumeCreateStorageType = ""

		vj, _ := json.Marshal(fixedVolume)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/volumes/", func(w http.ResponseWriter, req *http.Request) {
			var body model.VolumeRequest
			_ = json.NewDecoder(req.Body).Decode(&body)
			volumeCreateStorageType = string(body.StorageType)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if volumeDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			volumeDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewVolumeResource().(*volumeResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullVolState := func(id string) *volumeResourceModel {
		return &volumeResourceModel{
			ID: types.StringValue(id), BlockID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), Capacity: types.Int64Null(),
			RootDisk: types.BoolNull(), Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &volumeResourceModel{
			BlockID: types.StringValue("block-1"), Name: types.StringValue("test-vol"),
			Description: types.StringNull(), Capacity: types.Int64Value(50),
			ID: types.StringNull(), RootDisk: types.BoolNull(),
			Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Create sends storage_type", func() {
		plan := makePlan(ctx, sch, &volumeResourceModel{
			BlockID: types.StringValue("block-1"), Name: types.StringValue("test-vol"),
			Description: types.StringNull(), Capacity: types.Int64Value(50),
			StorageType: types.StringValue("local"),
			ID:          types.StringNull(), RootDisk: types.BoolNull(),
			Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(volumeCreateStorageType).To(Equal("local"))
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullVolState("vol-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state (same capacity)", func() {
		m := nullVolState("vol-1")
		m.BlockID = types.StringValue("block-1")
		m.Name = types.StringValue("test-vol")
		m.Capacity = types.Int64Value(50)
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update grows capacity when plan > state", func() {
		grownVol := fixedVolume
		grownVol.Capacity = 100
		grownJ, _ := json.Marshal(grownVol)

		mux2 := http.NewServeMux()
		mux2.HandleFunc("PATCH /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, fixedVolume)
		})
		mux2.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(grownJ) //nolint:errcheck
		})
		mux2.HandleFunc("POST /v1/test-realm/volumes/{id}/:grow", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			w.Write(grownJ) //nolint:errcheck
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewVolumeResource().(*volumeResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		stateM := &volumeResourceModel{
			ID: types.StringValue("vol-1"), BlockID: types.StringValue("block-1"),
			Name:        types.StringValue("test-vol"),
			Description: types.StringNull(), Capacity: types.Int64Value(50),
			RootDisk: types.BoolNull(), Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
		planM := &volumeResourceModel{
			ID: types.StringValue("vol-1"), BlockID: types.StringValue("block-1"),
			Name:        types.StringValue("test-vol"),
			Description: types.StringNull(), Capacity: types.Int64Value(100),
			RootDisk: types.BoolNull(), Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
		plan := makePlan(ctx, sch2, planM)
		state := makeState(ctx, sch2, stateM)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch2.Schema}}
		r2.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update succeeds when PATCH returns 202 Accepted (async flow)", func() {
		// Regression test: when the server returns 202 on PATCH /volumes/{id}/
		// the SDK must not error. The provider's waitForStatus loop then polls
		// GET until status == "ready".
		updatingVol := fixedVolume
		updatingVol.Status = model.StatusUpdating
		updatingJ, _ := json.Marshal(updatingVol)
		readyJ, _ := json.Marshal(fixedVolume) // fixedVolume has Status == StatusReady

		var getCallCount int
		mux2 := http.NewServeMux()
		mux2.HandleFunc("PATCH /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			// Server returns 202 with an "updating" body — this is the async flow
			// that previously caused the SDK to return an error.
			respondJSON(w, http.StatusAccepted, updatingVol)
		})
		mux2.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			getCallCount++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if getCallCount <= 1 {
				w.Write(updatingJ) //nolint:errcheck
			} else {
				w.Write(readyJ) //nolint:errcheck
			}
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewVolumeResource().(*volumeResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		m := &volumeResourceModel{
			ID: types.StringValue("vol-1"), BlockID: types.StringValue("block-1"),
			Name:        types.StringValue("test-vol"),
			Description: types.StringNull(), Capacity: types.Int64Value(50),
			RootDisk: types.BoolNull(), Status: types.StringNull(), VMID: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
		plan := makePlan(ctx, sch2, m)
		state := makeState(ctx, sch2, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch2.Schema}}
		r2.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullVolState("vol-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete detaches attached volume then deletes", func() {
		vmID := "vm-1"
		attachedVol := fixedVolume
		attachedVol.VM = &vmID
		attachedJ, _ := json.Marshal(attachedVol)
		detachedVol := fixedVolume
		detachedJ, _ := json.Marshal(detachedVol)

		var detached, deleted2 bool
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if deleted2 {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if detached {
				w.Write(detachedJ) //nolint:errcheck
			} else {
				w.Write(attachedJ) //nolint:errcheck
			}
		})
		mux2.HandleFunc("POST /v1/test-realm/volumes/{id}/:detach", func(w http.ResponseWriter, _ *http.Request) {
			detached = true
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(detachedJ) //nolint:errcheck
		})
		mux2.HandleFunc("DELETE /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			deleted2 = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewVolumeResource().(*volumeResource)
		r2.client = newClientFromURL(svr2.URL)
		sch2 := resourceSchema(ctx, r2)

		state := makeState(ctx, sch2, nullVolState("vol-1"))
		resp := &resource.DeleteResponse{}
		r2.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(detached).To(BeTrue())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullVolState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "vol-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── volumeAttachmentResource ─────────────────────────────────────────────────

var _ = Describe("volumeAttachmentResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *volumeAttachmentResource
		sch resource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		vmID := "vm-1"
		attached := fixedVolume
		attached.VM = &vmID
		vj, _ := json.Marshal(attached)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/volumes/{id}/:attach", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/volumes/{id}/:detach", func(w http.ResponseWriter, _ *http.Request) {
			// detach returns the volume detail
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})

		svr = httptest.NewServer(mux)
		r = NewVolumeAttachmentResource().(*volumeAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &volumeAttachmentResourceModel{
			VolumeID: types.StringValue("vol-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read keeps state when still attached", func() {
		state := makeState(ctx, sch, &volumeAttachmentResourceModel{
			VolumeID: types.StringValue("vol-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete detaches volume", func() {
		state := makeState(ctx, sch, &volumeAttachmentResourceModel{
			VolumeID: types.StringValue("vol-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update returns error diagnostic", func() {
		resp := &resource.UpdateResponse{}
		r.Update(ctx, resource.UpdateRequest{}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

// ─── publicIPResource ─────────────────────────────────────────────────────────

var _ = Describe("publicIPResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *publicIPResource
		sch resource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		ipStr := "1.2.3.4"
		pip := fixedPublicIP
		pip.IP = &ipStr
		pj, _ := json.Marshal(pip)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/public-ips/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewPublicIPResource().(*publicIPResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullPIPState := func(id string) *publicIPResourceModel {
		return &publicIPResourceModel{
			ID: types.StringValue(id), IP: types.StringNull(), IPFamily: types.Int64Null(),
			Description: types.StringNull(),
			Default:     types.BoolNull(), NetworkID: types.StringNull(), VMID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &publicIPResourceModel{
			IPFamily: types.Int64Value(4), NetworkID: types.StringValue("net-1"),
			Description: types.StringNull(),
			ID:          types.StringNull(), IP: types.StringNull(), Default: types.BoolNull(),
			VMID: types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullPIPState("pip-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullPIPState("pip-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		state := makeState(ctx, sch, nullPIPState("pip-1"))
		plan := makePlan(ctx, sch, &publicIPResourceModel{
			ID: types.StringValue("pip-1"), IP: types.StringNull(), IPFamily: types.Int64Null(),
			Description: types.StringValue("updated description"),
			Default:     types.BoolNull(), NetworkID: types.StringNull(), VMID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullPIPState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "pip-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── publicIPAttachmentResource ───────────────────────────────────────────────

var _ = Describe("publicIPAttachmentResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *publicIPAttachmentResource
		sch resource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		vmID := "vm-1"
		pip := fixedPublicIP
		pip.VM = &vmID
		ipStr := "1.2.3.4"
		pip.IP = &ipStr
		pj, _ := json.Marshal(pip)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/public-ips/{id}/:attach", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/public-ips/{id}/:detach", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})

		svr = httptest.NewServer(mux)
		r = NewPublicIPAttachmentResource().(*publicIPAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &publicIPAttachmentResourceModel{
			PublicIPID: types.StringValue("pip-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read keeps state when still attached", func() {
		state := makeState(ctx, sch, &publicIPAttachmentResourceModel{
			PublicIPID: types.StringValue("pip-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete detaches public IP", func() {
		state := makeState(ctx, sch, &publicIPAttachmentResourceModel{
			PublicIPID: types.StringValue("pip-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update returns error diagnostic", func() {
		resp := &resource.UpdateResponse{}
		r.Update(ctx, resource.UpdateRequest{}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

// ─── attachment retry on transient VM-not-ready ───────────────────────────────

// writeTransientVMNotReady writes a 409 response carrying an API error kind
// that retryOnTransientVMNotReady looks for.
func writeTransientVMNotReady(w http.ResponseWriter, kind string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":       "https://spec.example.com/errors",
		"request_id": "req-test",
		"errors": []map[string]any{{
			"path":    "",
			"kind":    kind,
			"message": "VM is not ready.",
		}},
	})
}

var _ = Describe("attachment retry on transient VM-not-ready", func() {
	var ctx context.Context
	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
	})
	AfterEach(func() { overridePollInterval = 0 })

	It("volumeAttachment retries Detach until VM is ready", func() {
		vmID := "vm-1"
		attached := fixedVolume
		attached.VM = &vmID
		detached := fixedVolume
		vjAttached, _ := json.Marshal(attached)
		vjDetached, _ := json.Marshal(detached)

		var detachCalls int
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vjDetached) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/volumes/{id}/:detach", func(w http.ResponseWriter, _ *http.Request) {
			detachCalls++
			if detachCalls == 1 {
				writeTransientVMNotReady(w, "compute.volumes.errors.attachedVmNotReady")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vjAttached) //nolint:errcheck
		})

		svr := httptest.NewServer(mux)
		defer svr.Close()
		r := NewVolumeAttachmentResource().(*volumeAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		state := makeState(ctx, sch, &volumeAttachmentResourceModel{
			VolumeID: types.StringValue("vol-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(detachCalls).To(BeNumerically(">=", 2))
	})

	It("volumeAttachment retries Attach until VM is ready", func() {
		vmID := "vm-1"
		attached := fixedVolume
		attached.VM = &vmID
		vj, _ := json.Marshal(attached)

		var attachCalls int
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/volumes/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/volumes/{id}/:attach", func(w http.ResponseWriter, _ *http.Request) {
			attachCalls++
			if attachCalls == 1 {
				writeTransientVMNotReady(w, "compute.volumes.errors.attachedVmNotReady")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(vj) //nolint:errcheck
		})

		svr := httptest.NewServer(mux)
		defer svr.Close()
		r := NewVolumeAttachmentResource().(*volumeAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		plan := makePlan(ctx, sch, &volumeAttachmentResourceModel{
			VolumeID: types.StringValue("vol-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(attachCalls).To(BeNumerically(">=", 2))
	})

	It("publicIPAttachment retries Detach until VM is ready", func() {
		vmID := "vm-1"
		pip := fixedPublicIP
		pip.VM = &vmID
		ipStr := "1.2.3.4"
		pip.IP = &ipStr
		pjAttached, _ := json.Marshal(pip)
		detached := fixedPublicIP
		detached.IP = &ipStr
		pjDetached, _ := json.Marshal(detached)

		var detachCalls int
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pjDetached) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/public-ips/{id}/:detach", func(w http.ResponseWriter, _ *http.Request) {
			detachCalls++
			if detachCalls == 1 {
				writeTransientVMNotReady(w, "compute.publicIps.errors.targetVmNotReady")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pjAttached) //nolint:errcheck
		})

		svr := httptest.NewServer(mux)
		defer svr.Close()
		r := NewPublicIPAttachmentResource().(*publicIPAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		state := makeState(ctx, sch, &publicIPAttachmentResourceModel{
			PublicIPID: types.StringValue("pip-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(detachCalls).To(BeNumerically(">=", 2))
	})

	It("publicIPAttachment retries Attach until VM is ready", func() {
		vmID := "vm-1"
		pip := fixedPublicIP
		pip.VM = &vmID
		ipStr := "1.2.3.4"
		pip.IP = &ipStr
		pj, _ := json.Marshal(pip)

		var attachCalls int
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/public-ips/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})
		mux.HandleFunc("POST /v1/test-realm/public-ips/{id}/:attach", func(w http.ResponseWriter, _ *http.Request) {
			attachCalls++
			if attachCalls == 1 {
				writeTransientVMNotReady(w, "compute.publicIps.errors.targetVmNotReady")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(pj) //nolint:errcheck
		})

		svr := httptest.NewServer(mux)
		defer svr.Close()
		r := NewPublicIPAttachmentResource().(*publicIPAttachmentResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		plan := makePlan(ctx, sch, &publicIPAttachmentResourceModel{
			PublicIPID: types.StringValue("pip-1"), VMID: types.StringValue("vm-1"),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(attachCalls).To(BeNumerically(">=", 2))
	})
})

// ─── portForwardResource ──────────────────────────────────────────────────────

var _ = Describe("portForwardResource CRUD", func() {
	var (
		ctx           context.Context
		svr           *httptest.Server
		r             *portForwardResource
		sch           resource.SchemaResponse
		patchBody     model.PatchedPortForwardRequest
		patchReceived bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		patchBody = model.PatchedPortForwardRequest{}
		patchReceived = false

		fj, _ := json.Marshal(fixedPortForward)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/forwards/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(fj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/forwards/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(fj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/forwards/{id}/", func(w http.ResponseWriter, req *http.Request) {
			patchReceived = true
			_ = json.NewDecoder(req.Body).Decode(&patchBody)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(fj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/forwards/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewPortForwardResource().(*portForwardResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullPFState := func(id string) *portForwardResourceModel {
		return &portForwardResourceModel{
			ID: types.StringValue(id), NetworkID: types.StringNull(), ListenerID: types.StringNull(),
			Protocol: types.StringNull(), Target: types.StringNull(), Description: types.StringNull(),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
			Status:           types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &portForwardResourceModel{
			NetworkID: types.StringValue("net-1"), ListenerID: types.StringValue("pip-1"),
			Protocol: types.StringValue("tcp"), Target: types.StringValue("10.0.0.1"),
			Description:      types.StringNull(),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
			ID:               types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullPFState("pf-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update stores updated state", func() {
		m := nullPFState("pf-1")
		m.ListenerID = types.StringValue("pip-1")
		m.Protocol = types.StringValue("tcp")
		m.Target = types.StringValue("10.0.0.1")
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(patchReceived).To(BeTrue())
		Expect(patchBody.ListenIP).To(Equal("pip-1"))
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullPFState("pf-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullPFState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "pf-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── loadBalancerResource ─────────────────────────────────────────────────────

var _ = Describe("loadBalancerResource CRUD", func() {
	var (
		ctx            context.Context
		svr            *httptest.Server
		r              *loadBalancerResource
		sch            resource.SchemaResponse
		lbDeleted      bool
		createBody     model.LoadBalancerRequest
		createReceived bool
		patchBody      model.PatchedLoadBalancerRequest
		patchReceived  bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		lbDeleted = false
		createBody = model.LoadBalancerRequest{}
		createReceived = false
		patchBody = model.PatchedLoadBalancerRequest{}
		patchReceived = false

		lj, _ := json.Marshal(fixedLoadBalancer)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/load-balancers/", func(w http.ResponseWriter, req *http.Request) {
			createReceived = true
			_ = json.NewDecoder(req.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(lj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/load-balancers/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if lbDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(lj) //nolint:errcheck
		})
		mux.HandleFunc("PATCH /v1/test-realm/load-balancers/{id}/", func(w http.ResponseWriter, req *http.Request) {
			patchReceived = true
			_ = json.NewDecoder(req.Body).Decode(&patchBody)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(lj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/load-balancers/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			lbDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewLoadBalancerResource().(*loadBalancerResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullLBState := func(id string) *loadBalancerResourceModel {
		return &loadBalancerResourceModel{
			ID: types.StringValue(id), Name: types.StringNull(), Listener: types.StringNull(),
			Protocol: types.StringNull(), DistrictID: types.StringNull(),
			TargetGroupID: types.StringNull(), ProductID: types.StringNull(),
			IPFamily: types.Int64Null(), Description: types.StringNull(),
			SourcePorts:      types.ListNull(types.StringType),
			DestinationPorts: types.ListNull(types.StringType),
			Status:           types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		sourcePorts, _ := stringsToList(ctx, []string{"80"})
		destPorts, _ := stringsToList(ctx, []string{"8080"})
		plan := makePlan(ctx, sch, &loadBalancerResourceModel{
			Name: types.StringValue("test-lb"), Protocol: types.StringValue("tcp"),
			SourcePorts: sourcePorts, DestinationPorts: destPorts,
			DistrictID: types.StringValue("district-1"), TargetGroupID: types.StringValue("tg-1"),
			IPFamily: types.Int64Value(4), Description: types.StringNull(),
			ID: types.StringNull(), Listener: types.StringNull(), ProductID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(createReceived).To(BeTrue())
		Expect(createBody.Name).To(Equal("test-lb"))
		Expect(createBody.Protocol).To(Equal(model.LoadBalancerProtocolTCP))
		Expect(createBody.SourcePorts).To(Equal([]string{"80"}))
		Expect(createBody.DestinationPorts).To(Equal([]string{"8080"}))
		Expect(createBody.DistrictID).To(Equal("district-1"))
		Expect(createBody.TargetGroupID).To(Equal("tg-1"))
		Expect(createBody.IpFamily).To(Equal(model.IpFamily4))
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullLBState("lb-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read removes resource when not found", func() {
		lbDeleted = true
		state := makeState(ctx, sch, nullLBState("lb-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(resp.State.Raw.IsNull()).To(BeTrue())
	})

	It("Update stores updated state", func() {
		m := nullLBState("lb-1")
		m.Name = types.StringValue("test-lb")
		m.Protocol = types.StringValue("tcp")
		m.DistrictID = types.StringValue("district-1")
		m.TargetGroupID = types.StringValue("tg-1")
		m.IPFamily = types.Int64Value(4)
		plan := makePlan(ctx, sch, m)
		state := makeState(ctx, sch, m)
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(patchReceived).To(BeTrue())
		Expect(patchBody.Protocol).To(Equal(model.LoadBalancerProtocolTCP))
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullLBState("lb-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullLBState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "lb-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── snapshotResource ─────────────────────────────────────────────────────────

var _ = Describe("snapshotResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *snapshotResource
		sch resource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		sj, _ := json.Marshal(fixedSnapshot)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/snapshots/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(sj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/snapshots/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(sj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/snapshots/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewSnapshotResource().(*snapshotResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullSnapState := func(id string) *snapshotResourceModel {
		return &snapshotResourceModel{
			ID: types.StringValue(id), VMID: types.StringNull(), Name: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &snapshotResourceModel{
			VMID: types.StringValue("vm-1"), Name: types.StringValue("test-snap"),
			ID: types.StringNull(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullSnapState("snap-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullSnapState("snap-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update returns error diagnostic", func() {
		resp := &resource.UpdateResponse{}
		r.Update(ctx, resource.UpdateRequest{}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullSnapState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "snap-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── templateResource ─────────────────────────────────────────────────────────

var _ = Describe("templateResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *templateResource
		sch resource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond

		tj, _ := json.Marshal(fixedTemplate)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/templates/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write(tj) //nolint:errcheck
		})
		mux.HandleFunc("GET /v1/test-realm/templates/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write(tj) //nolint:errcheck
		})
		mux.HandleFunc("DELETE /v1/test-realm/templates/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewTemplateResource().(*templateResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() { svr.Close(); overridePollInterval = 0 })

	nullTmplState := func(id string) *templateResourceModel {
		return &templateResourceModel{
			ID: types.StringValue(id), VMID: types.StringNull(), Name: types.StringNull(),
			Description: types.StringNull(), BlockID: types.StringNull(), ImageID: types.StringNull(),
			DiskSize: types.Int64Null(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		}
	}

	It("Create stores state", func() {
		plan := makePlan(ctx, sch, &templateResourceModel{
			VMID: types.StringValue("vm-1"), Name: types.StringValue("test-tmpl"),
			Description: types.StringNull(),
			ID:          types.StringNull(), BlockID: types.StringNull(), ImageID: types.StringNull(),
			DiskSize: types.Int64Null(), Status: types.StringNull(),
			CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read populates state", func() {
		state := makeState(ctx, sch, nullTmplState("tmpl-1"))
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Delete succeeds", func() {
		state := makeState(ctx, sch, nullTmplState("tmpl-1"))
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Update returns error diagnostic", func() {
		resp := &resource.UpdateResponse{}
		r.Update(ctx, resource.UpdateRequest{}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})

	It("ImportState sets ID", func() {
		resp := &resource.ImportStateResponse{State: makeState(ctx, sch, nullTmplState(""))}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "tmpl-1"}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── blocksDataSource ─────────────────────────────────────────────────────────

var _ = Describe("blocksDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *blocksDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 1,
			"results": []model.Block{{
				ID: "block-1", RegionID: "region-1", Name: "eu-1",
				District: 1, Identifier: "eu1a",
				Architecture: model.ArchitectureAmd64, Optimization: model.OptimizationGeneral,
			}},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/blocks/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewBlocksDataSource().(*blocksDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read populates blocks", func() {
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── blockDataSource ──────────────────────────────────────────────────────────

var _ = Describe("blockDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *blockDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 1,
			"results": []model.Block{{
				ID: "block-1", RegionID: "region-1", Name: "eu-1",
				District: 1, Identifier: "eu1a",
				Architecture: model.ArchitectureAmd64, Optimization: model.OptimizationGeneral,
			}},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/blocks/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewBlockDataSource().(*blockDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read finds block by ID", func() {
		cfg := makeDatasourceConfig(ctx, sch, &blockDataSourceModel{
			ID: types.StringValue("block-1"), RegionID: types.StringNull(),
			Name: types.StringNull(), District: types.Int64Null(),
			Identifier: types.StringNull(), Architecture: types.StringNull(),
			Optimization: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read errors when block not found", func() {
		cfg := makeDatasourceConfig(ctx, sch, &blockDataSourceModel{
			ID: types.StringValue("nonexistent"), RegionID: types.StringNull(),
			Name: types.StringNull(), District: types.Int64Null(),
			Identifier: types.StringNull(), Architecture: types.StringNull(),
			Optimization: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

// ─── districtDataSource ───────────────────────────────────────────────────────

var _ = Describe("districtDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *districtDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 1,
			"results": []model.District{{
				ID: "district-1", RegionID: "region-1", DataCenter: 1, Slug: "eu1a",
			}},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/districts/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewDistrictDataSource().(*districtDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read finds district by ID", func() {
		cfg := makeDatasourceConfig(ctx, sch, &districtModel{
			ID: types.StringValue("district-1"), RegionID: types.StringNull(),
			DataCenter: types.Int64Null(), Slug: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read errors when district not found", func() {
		cfg := makeDatasourceConfig(ctx, sch, &districtModel{
			ID: types.StringValue("nonexistent"), RegionID: types.StringNull(),
			DataCenter: types.Int64Null(), Slug: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

// ─── compute products ─────────────────────────────────────────────────────────

// newComputeProductsMux serves the typed vm-, volume-, public-ip- and
// load-balancer-products endpoints with one product each.
func newComputeProductsMux() *http.ServeMux {
	page := func(results any) map[string]any {
		return map[string]any{"count": 1, "results": results}
	}
	vm := model.VMProduct{
		ID: "vm-prod-1", Name: "d4", Active: true, BlockIds: []string{"block-1"},
		Unit: model.UnitMinutes, Architecture: model.ArchitectureAmd64, CPUCount: 4, RAMSize: 8192,
	}
	volume := model.VolumeProduct{ID: "vol-prod-1", Name: "standard", Active: true, StorageType: model.StorageTypeStandard}
	ip := model.PublicIPProduct{ID: "ip-prod-1", Name: "ipv4", Active: true, IPFamily: model.IpFamily4}
	lb := model.LoadBalancerProduct{ID: "lb-prod-1", Name: "lb-v4", Active: true, IPFamily: model.IpFamily4}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/vm-products/", func(w http.ResponseWriter, _ *http.Request) {
		respondJSON(w, http.StatusOK, page([]model.VMProduct{vm}))
	})
	mux.HandleFunc("GET /v1/vm-products/{id}/", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != vm.ID {
			respondJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		respondJSON(w, http.StatusOK, vm)
	})
	mux.HandleFunc("GET /v1/volume-products/", func(w http.ResponseWriter, _ *http.Request) {
		respondJSON(w, http.StatusOK, page([]model.VolumeProduct{volume}))
	})
	mux.HandleFunc("GET /v1/public-ip-products/", func(w http.ResponseWriter, _ *http.Request) {
		respondJSON(w, http.StatusOK, page([]model.PublicIPProduct{ip}))
	})
	mux.HandleFunc("GET /v1/load-balancer-products/", func(w http.ResponseWriter, _ *http.Request) {
		respondJSON(w, http.StatusOK, page([]model.LoadBalancerProduct{lb}))
	})
	return mux
}

// ─── productsDataSource ───────────────────────────────────────────────────────

var _ = Describe("productsDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *productsDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		svr = httptest.NewServer(newComputeProductsMux())
		d = NewProductsDataSource().(*productsDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read aggregates products of all kinds", func() {
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state productsDataSourceModel
		Expect(resp.State.Get(ctx, &state)).To(BeEmpty())
		kinds := map[string]string{}
		for _, p := range state.Products {
			kinds[p.ID.ValueString()] = p.Kind.ValueString()
		}
		Expect(kinds).To(Equal(map[string]string{
			"vm-prod-1":  "vm",
			"vol-prod-1": "volume",
			"ip-prod-1":  "ip",
			"lb-prod-1":  "loadbalancer",
		}))
		Expect(state.Products[0].ProductData.ValueString()).To(ContainSubstring(`"cpu_count":4`))
	})
})

// ─── productDataSource ────────────────────────────────────────────────────────

var _ = Describe("productDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *productDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()
		svr = httptest.NewServer(newComputeProductsMux())
		d = NewProductDataSource().(*productDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	config := func(id string) *productDataSourceModel {
		return &productDataSourceModel{
			ID: types.StringValue(id), Name: types.StringNull(),
			Description: types.StringNull(), Kind: types.StringNull(),
			Unit: types.StringNull(), Weight: types.Int64Null(),
			MicroCreditsPerUnit: types.Int64Null(), Active: types.BoolNull(),
			BlockIds: types.ListNull(types.StringType), ProductData: types.StringNull(),
		}
	}

	It("Read finds product by ID", func() {
		cfg := makeDatasourceConfig(ctx, sch, config("vol-prod-1"))
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state productDataSourceModel
		Expect(resp.State.Get(ctx, &state)).To(BeEmpty())
		Expect(state.Kind.ValueString()).To(Equal("volume"))
	})

	It("Read errors when product not found", func() {
		cfg := makeDatasourceConfig(ctx, sch, config("nonexistent"))
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

// ─── typed compute product data sources ───────────────────────────────────────

var _ = Describe("typed compute product data sources", func() {
	var (
		ctx context.Context
		svr *httptest.Server
	)

	BeforeEach(func() {
		ctx = context.Background()
		svr = httptest.NewServer(newComputeProductsMux())
	})

	AfterEach(func() { svr.Close() })

	DescribeTable("list Read populates products",
		func(newDS func() datasource.DataSource, id string) {
			d := newDS()
			d.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: newClientFromURL(svr.URL)}, &datasource.ConfigureResponse{})
			sch := datasourceSchema(ctx, d)
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
			d.Read(ctx, datasource.ReadRequest{}, resp)
			Expect(resp.Diagnostics).To(BeEmpty())

			var got types.String
			Expect(resp.State.GetAttribute(ctx, path.Root("products").AtListIndex(0).AtName("id"), &got)).To(BeEmpty())
			Expect(got.ValueString()).To(Equal(id))
		},
		Entry("vm", NewVMProductsDataSource, "vm-prod-1"),
		Entry("volume", NewVolumeProductsDataSource, "vol-prod-1"),
		Entry("public ip", NewPublicIPProductsDataSource, "ip-prod-1"),
		Entry("load balancer", NewLoadBalancerProductsDataSource, "lb-prod-1"),
	)

	It("single Read fetches a VM product by ID", func() {
		d := NewVMProductDataSource().(*computeProductDataSource[model.VMProduct, vmProductModel])
		d.client = newClientFromURL(svr.URL)
		sch := datasourceSchema(ctx, d)
		cfg := makeDatasourceConfig(ctx, sch, &vmProductModel{
			ID: types.StringValue("vm-prod-1"), Name: types.StringNull(), Description: types.StringNull(),
			Active: types.BoolNull(), BlockIds: types.ListNull(types.StringType), Unit: types.StringNull(),
			Weight: types.Int64Null(), MicroCreditsPerUnit: types.Int64Null(),
			Architecture: types.StringNull(), Category: types.StringNull(),
			CPUCount: types.Int64Null(), RAMSize: types.Int64Null(), NICSpeed: types.Int64Null(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state vmProductModel
		Expect(resp.State.Get(ctx, &state)).To(BeEmpty())
		Expect(state.CPUCount.ValueInt64()).To(Equal(int64(4)))
		Expect(state.Architecture.ValueString()).To(Equal("amd64"))
	})

	It("single Read errors when the VM product does not exist", func() {
		d := NewVMProductDataSource().(*computeProductDataSource[model.VMProduct, vmProductModel])
		d.client = newClientFromURL(svr.URL)
		sch := datasourceSchema(ctx, d)
		cfg := makeDatasourceConfig(ctx, sch, &vmProductModel{
			ID: types.StringValue("nonexistent"), Name: types.StringNull(), Description: types.StringNull(),
			Active: types.BoolNull(), BlockIds: types.ListNull(types.StringType), Unit: types.StringNull(),
			Weight: types.Int64Null(), MicroCreditsPerUnit: types.Int64Null(),
			Architecture: types.StringNull(), Category: types.StringNull(),
			CPUCount: types.Int64Null(), RAMSize: types.Int64Null(), NICSpeed: types.Int64Null(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics.HasError()).To(BeTrue())
	})
})

// ─── object storage bucket products ───────────────────────────────────────────

// newBucketProductsMux serves the object storage bucket-products endpoint with one product.
func newBucketProductsMux() *http.ServeMux {
	p := osmodel.BucketProduct{ID: "bucket-prod-1", Name: "standard", Active: true, Unit: osmodel.UnitGigabyteHours, MicroCreditsPerUnit: 42,
		MinQuotaBytes: 1000, MaxQuotaBytes: 5000, DefaultQuotaBytes: 2000}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/bucket-products/", func(w http.ResponseWriter, _ *http.Request) {
		respondJSON(w, http.StatusOK, map[string]any{"count": 1, "results": []osmodel.BucketProduct{p}})
	})
	mux.HandleFunc("GET /v1/bucket-products/{id}/", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != p.ID {
			respondJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		respondJSON(w, http.StatusOK, p)
	})
	return mux
}

var _ = Describe("object storage bucket product data sources", func() {
	var (
		ctx context.Context
		svr *httptest.Server
	)

	BeforeEach(func() {
		ctx = context.Background()
		svr = httptest.NewServer(newBucketProductsMux())
	})

	AfterEach(func() { svr.Close() })

	bucketProductConfig := func(id string) *objectStorageBucketProductModel {
		return &objectStorageBucketProductModel{
			ID: types.StringValue(id), Name: types.StringNull(), Description: types.StringNull(),
			Active: types.BoolNull(), Unit: types.StringNull(),
			Weight: types.Int64Null(), MicroCreditsPerUnit: types.Int64Null(),
			MinQuotaBytes: types.Int64Null(), MaxQuotaBytes: types.Int64Null(), DefaultQuotaBytes: types.Int64Null(),
		}
	}

	DescribeTable("list Read populates products",
		func(newDS func() datasource.DataSource) {
			d := newDS()
			d.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: newClientFromURL(svr.URL)}, &datasource.ConfigureResponse{})
			sch := datasourceSchema(ctx, d)
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
			d.Read(ctx, datasource.ReadRequest{}, resp)
			Expect(resp.Diagnostics).To(BeEmpty())

			var got types.String
			Expect(resp.State.GetAttribute(ctx, path.Root("products").AtListIndex(0).AtName("id"), &got)).To(BeEmpty())
			Expect(got.ValueString()).To(Equal("bucket-prod-1"))
		},
		Entry("bucket products", NewObjectStorageBucketProductsDataSource),
		Entry("deprecated object storage products", NewObjectStorageProductsDataSource),
	)

	It("single Read fetches a bucket product by ID", func() {
		d := NewObjectStorageBucketProductDataSource().(*computeProductDataSource[osmodel.BucketProduct, objectStorageBucketProductModel])
		d.client = newClientFromURL(svr.URL)
		sch := datasourceSchema(ctx, d)
		cfg := makeDatasourceConfig(ctx, sch, bucketProductConfig("bucket-prod-1"))
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state objectStorageBucketProductModel
		Expect(resp.State.Get(ctx, &state)).To(BeEmpty())
		Expect(state.Name.ValueString()).To(Equal("standard"))
		Expect(state.MicroCreditsPerUnit.ValueInt64()).To(Equal(int64(42)))
		Expect(state.MinQuotaBytes.ValueInt64()).To(Equal(int64(1000)))
		Expect(state.MaxQuotaBytes.ValueInt64()).To(Equal(int64(5000)))
		Expect(state.DefaultQuotaBytes.ValueInt64()).To(Equal(int64(2000)))
	})

	It("single Read errors when the bucket product does not exist", func() {
		d := NewObjectStorageBucketProductDataSource().(*computeProductDataSource[osmodel.BucketProduct, objectStorageBucketProductModel])
		d.client = newClientFromURL(svr.URL)
		sch := datasourceSchema(ctx, d)
		cfg := makeDatasourceConfig(ctx, sch, bucketProductConfig("nonexistent"))
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics.HasError()).To(BeTrue())
	})

	It("deprecated single Read fetches via the bucket-products endpoint", func() {
		d := NewObjectStorageProductDataSource().(*objectStorageProductDataSource)
		d.client = newClientFromURL(svr.URL)
		sch := datasourceSchema(ctx, d)
		cfg := makeDatasourceConfig(ctx, sch, &objectStorageProductModel{
			ID: types.StringValue("bucket-prod-1"), Name: types.StringNull(), Description: types.StringNull(),
			Unit: types.StringNull(), MicroCreditsPerUnit: types.Int64Null(),
			Weight: types.Int64Null(), Active: types.BoolNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state objectStorageProductModel
		Expect(resp.State.Get(ctx, &state)).To(BeEmpty())
		Expect(state.Name.ValueString()).To(Equal("standard"))
	})
})

// ─── vmImagesDataSource ───────────────────────────────────────────────────────

var _ = Describe("vmImagesDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *vmImagesDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 1,
			"results": []model.VMImage{{
				ID: "img-1", Name: "ubuntu-22.04",
				Architecture: model.ArchitectureAmd64,
			}},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/vm-images/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewVMImagesDataSource().(*vmImagesDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read populates vm_images", func() {
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})
})

// ─── vmImageDataSource ────────────────────────────────────────────────────────

var _ = Describe("vmImageDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *vmImageDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 1,
			"results": []model.VMImage{{
				ID: "img-1", Name: "ubuntu-22.04",
				Architecture: model.ArchitectureAmd64,
			}},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/vm-images/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewVMImageDataSource().(*vmImageDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read finds image by ID", func() {
		cfg := makeDatasourceConfig(ctx, sch, &vmImageDataSourceModel{
			ID: types.StringValue("img-1"), Name: types.StringNull(),
			Architecture: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read errors when image not found", func() {
		cfg := makeDatasourceConfig(ctx, sch, &vmImageDataSourceModel{
			ID: types.StringValue("nonexistent"), Name: types.StringNull(),
			Architecture: types.StringNull(),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).NotTo(BeEmpty())
	})
})

var _ = Describe("networkPublicIPsDataSource Read", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		d   *networkPublicIPsDataSource
		sch datasource.SchemaResponse
	)

	BeforeEach(func() {
		ctx = context.Background()

		page := map[string]any{
			"count": 3,
			"results": []model.PublicIP{
				{ID: "pip-v4", IP: strPtr("203.0.113.5"), IPFamily: 4, Network: "net-1", Default: true},
				{ID: "pip-v6", IP: strPtr("2001:db8::1"), IPFamily: 6, Network: "net-1", Default: true},
				{ID: "pip-extra", IP: strPtr("203.0.113.9"), IPFamily: 4, Network: "net-1", Default: false},
			},
		}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/test-realm/public-ips/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, page)
		})

		svr = httptest.NewServer(mux)
		d = NewNetworkPublicIPsDataSource().(*networkPublicIPsDataSource)
		d.client = newClientFromURL(svr.URL)
		sch = datasourceSchema(ctx, d)
	})

	AfterEach(func() { svr.Close() })

	It("Read lists all public IPs attached to the network", func() {
		cfg := makeDatasourceConfig(ctx, sch, &networkPublicIPsDataSourceModel{
			NetworkID: types.StringValue("net-1"),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var got networkPublicIPsDataSourceModel
		resp.State.Get(ctx, &got) //nolint:errcheck
		Expect(got.PublicIPs).To(HaveLen(3))

		var defaultV4, defaultV6 *publicIPDataModel
		for i := range got.PublicIPs {
			p := got.PublicIPs[i]
			if !p.Default.ValueBool() {
				continue
			}
			switch p.IPFamily.ValueInt64() {
			case 4:
				defaultV4 = &p
			case 6:
				defaultV6 = &p
			}
		}
		Expect(defaultV4).NotTo(BeNil())
		Expect(defaultV4.ID.ValueString()).To(Equal("pip-v4"))
		Expect(defaultV4.IP.ValueString()).To(Equal("203.0.113.5"))
		Expect(defaultV6).NotTo(BeNil())
		Expect(defaultV6.ID.ValueString()).To(Equal("pip-v6"))
		Expect(defaultV6.IP.ValueString()).To(Equal("2001:db8::1"))
	})

	It("Read returns an empty list when the network has no public IPs", func() {
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/public-ips/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, map[string]any{"count": 0, "results": []model.PublicIP{}})
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		d2 := NewNetworkPublicIPsDataSource().(*networkPublicIPsDataSource)
		d2.client = newClientFromURL(svr2.URL)
		sch2 := datasourceSchema(ctx, d2)

		cfg := makeDatasourceConfig(ctx, sch2, &networkPublicIPsDataSourceModel{
			NetworkID: types.StringValue("net-1"),
		})
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sch2.Schema}}
		d2.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var got networkPublicIPsDataSourceModel
		resp.State.Get(ctx, &got) //nolint:errcheck
		Expect(got.PublicIPs).To(BeEmpty())
	})
})

// ─── objectStorageBucketResource Update quota ─────────────────────────────────

var _ = Describe("objectStorageBucketResource Update quota", func() {
	var (
		ctx         context.Context
		mux         *http.ServeMux
		svr         *httptest.Server
		r           *objectStorageBucketResource
		sch         resource.SchemaResponse
		fixedBucket osmodel.Bucket
		growCalled  bool
		growQuota   int
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		growCalled = false
		growQuota = 0

		fixedBucket = osmodel.Bucket{
			ID:        "bucket-1",
			Name:      "test-bucket",
			Quota:     100,
			Status:    osmodel.StatusReady,
			CreatedAt: fixedTime,
			UpdatedAt: fixedTime,
		}

		mux = http.NewServeMux()

		// PATCH returns the bucket (description-only update)
		mux.HandleFunc("PATCH /v1/test-realm/buckets/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, fixedBucket)
		})

		// GET returns the bucket (used by waitForStatus and the final read)
		mux.HandleFunc("GET /v1/test-realm/buckets/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, fixedBucket)
		})

		// Grow action
		mux.HandleFunc("POST /v1/test-realm/buckets/{id}/:grow", func(w http.ResponseWriter, req *http.Request) {
			growCalled = true
			var body osmodel.BucketGrowRequest
			_ = json.NewDecoder(req.Body).Decode(&body)
			growQuota = body.Quota
			// Advance fixedBucket quota so the poll loop terminates.
			fixedBucket.Quota = growQuota
			respondJSON(w, http.StatusAccepted, fixedBucket)
		})

		svr = httptest.NewServer(mux)
		r = NewObjectStorageBucketResource().(*objectStorageBucketResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() {
		svr.Close()
		overridePollInterval = 0
	})

	It("positive quota delta calls Grow with new quota", func() {
		state := makeState(ctx, sch, &objectStorageBucketResourceModel{
			ID: types.StringValue("bucket-1"), Name: types.StringValue("test-bucket"),
			Description: types.StringNull(), Quota: types.Int64Value(100),
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			UpdatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
		})
		plan := makePlan(ctx, sch, &objectStorageBucketResourceModel{
			ID: types.StringValue("bucket-1"), Name: types.StringValue("test-bucket"),
			Description: types.StringNull(), Quota: types.Int64Value(200),
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			UpdatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
		})
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(growCalled).To(BeTrue())
		Expect(growQuota).To(Equal(200))
	})

	It("zero quota delta skips Grow", func() {
		state := makeState(ctx, sch, &objectStorageBucketResourceModel{
			ID: types.StringValue("bucket-1"), Name: types.StringValue("test-bucket"),
			Description: types.StringNull(), Quota: types.Int64Value(100),
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			UpdatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
		})
		plan := makePlan(ctx, sch, &objectStorageBucketResourceModel{
			ID: types.StringValue("bucket-1"), Name: types.StringValue("test-bucket"),
			Description: types.StringNull(), Quota: types.Int64Value(100),
			Status:    types.StringValue("ready"),
			CreatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			UpdatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
		})
		resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(growCalled).To(BeFalse())
	})

})

// ─── objectStorageUserResource ────────────────────────────────────────────────

var _ = Describe("objectStorageUserResource CRUD", func() {
	var (
		ctx context.Context
		svr *httptest.Server
		r   *objectStorageUserResource
		sch resource.SchemaResponse

		fixedOSUser   osmodel.User
		osUserDeleted bool
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
		osUserDeleted = false

		fixedOSUser = osmodel.User{
			ID:        "osuser-1",
			Name:      "test-user",
			AccountID: "account-1",
			AccessKey: "AKTESTSTAGEFOUR",
			SecretKey: "SKTESTSTAGEFOUR",
			Status:    osmodel.StatusReady,
			CreatedAt: fixedTime,
			UpdatedAt: fixedTime,
		}

		// fixedOSUserGet models the real API: GET responses include access_key but NOT secret_key.
		fixedOSUserGet := fixedOSUser
		fixedOSUserGet.SecretKey = ""

		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/users/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusCreated, fixedOSUser)
		})
		mux.HandleFunc("GET /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			if osUserDeleted {
				respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
				return
			}
			respondJSON(w, http.StatusOK, fixedOSUserGet)
		})
		mux.HandleFunc("PATCH /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusOK, fixedOSUserGet)
		})
		mux.HandleFunc("DELETE /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			osUserDeleted = true
			w.WriteHeader(http.StatusNoContent)
		})

		svr = httptest.NewServer(mux)
		r = NewObjectStorageUserResource().(*objectStorageUserResource)
		r.client = newClientFromURL(svr.URL)
		sch = resourceSchema(ctx, r)
	})

	AfterEach(func() {
		svr.Close()
		overridePollInterval = 0
	})

	It("Create stores access_key and secret_key from API response", func() {
		plan := makePlan(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringNull(), Name: types.StringValue("test-user"),
			Description: types.StringNull(), UserID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
			AccessKey: types.StringNull(), SecretKey: types.StringNull(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var state objectStorageUserResourceModel
		resp.State.Get(ctx, &state) //nolint:errcheck
		Expect(state.AccessKey.ValueString()).To(Equal("AKTESTSTAGEFOUR"))
		Expect(state.SecretKey.ValueString()).To(Equal("SKTESTSTAGEFOUR"))
	})

	It("Read populates access_key from GET response", func() {
		state := makeState(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringValue("osuser-1"), Name: types.StringNull(),
			Description: types.StringNull(), UserID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
			AccessKey: types.StringNull(), SecretKey: types.StringNull(),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var out objectStorageUserResourceModel
		resp.State.Get(ctx, &out) //nolint:errcheck
		// GET returns access_key but NOT secret_key (create-time-only by API design).
		Expect(out.AccessKey.ValueString()).To(Equal("AKTESTSTAGEFOUR"))
		Expect(out.SecretKey.ValueString()).To(BeEmpty())
	})

	It("Read does not wipe secret_key previously stored in state", func() {
		// Seed state with a secret_key (as would be set after Create).
		state := makeState(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringValue("osuser-1"), Name: types.StringValue("test-user"),
			Description: types.StringNull(), UserID: types.StringValue("account-1"),
			Status:    types.StringValue(string(osmodel.StatusReady)),
			CreatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			UpdatedAt: types.StringValue(fixedTime.Format(time.RFC3339)),
			AccessKey: types.StringValue("AKTESTSTAGEFOUR"),
			SecretKey: types.StringValue("PRESERVED_SK"),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		// The stub GET handler returns fixedOSUserGet which has SecretKey == "".
		r.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())

		var out objectStorageUserResourceModel
		resp.State.Get(ctx, &out) //nolint:errcheck
		// secret_key must be preserved; the GET response omitting it must not wipe state.
		Expect(out.SecretKey.ValueString()).To(Equal("PRESERVED_SK"))
		Expect(out.AccessKey.ValueString()).To(Equal("AKTESTSTAGEFOUR"))
	})

	It("Delete waits until the user is gone", func() {
		state := makeState(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringValue("osuser-1"), Name: types.StringNull(),
			Description: types.StringNull(), UserID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
			AccessKey: types.StringNull(), SecretKey: types.StringNull(),
		})
		resp := &resource.DeleteResponse{}
		r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(osUserDeleted).To(BeTrue())
	})

	It("Delete treats an already-deleted user as a no-op", func() {
		mux2 := http.NewServeMux()
		mux2.HandleFunc("DELETE /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewObjectStorageUserResource().(*objectStorageUserResource)
		r2.client = newClientFromURL(svr2.URL)

		state := makeState(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringValue("osuser-1"), Name: types.StringNull(),
			Description: types.StringNull(), UserID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
			AccessKey: types.StringNull(), SecretKey: types.StringNull(),
		})
		resp := &resource.DeleteResponse{}
		r2.Delete(ctx, resource.DeleteRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
	})

	It("Read removes resource when not found", func() {
		mux2 := http.NewServeMux()
		mux2.HandleFunc("GET /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
		})
		svr2 := httptest.NewServer(mux2)
		defer svr2.Close()
		r2 := NewObjectStorageUserResource().(*objectStorageUserResource)
		r2.client = newClientFromURL(svr2.URL)

		state := makeState(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringValue("osuser-1"), Name: types.StringNull(),
			Description: types.StringNull(), UserID: types.StringNull(),
			Status: types.StringNull(), CreatedAt: types.StringNull(), UpdatedAt: types.StringNull(),
			AccessKey: types.StringNull(), SecretKey: types.StringNull(),
		})
		resp := &resource.ReadResponse{State: tfsdk.State{Schema: sch.Schema}}
		r2.Read(ctx, resource.ReadRequest{State: state}, resp)
		Expect(resp.Diagnostics).To(BeEmpty())
		Expect(resp.State.Raw.IsNull()).To(BeTrue())
	})
})
