package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	commonmodel "go.eoscloud.io/go-eoscloud/eoscloud/common/model"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
)

// A Create whose API call succeeded but whose wait/read-back failed must leave
// the new object in state (the framework then marks it tainted) instead of
// orphaning it.
var _ = Describe("partial state on failed Create", func() {
	var (
		ctx context.Context
		svr *httptest.Server
	)

	BeforeEach(func() {
		ctx = context.Background()
		overridePollInterval = time.Millisecond
	})

	AfterEach(func() {
		if svr != nil {
			svr.Close()
		}
		overridePollInterval = 0
	})

	It("vm: keeps the id when waiting for readiness fails", func() {
		vj, _ := json.Marshal(fixedVM)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/vms/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusCreated, json.RawMessage(vj))
		})
		// The VM vanishes while polling, so the wait fails.
		mux.HandleFunc("GET /v1/test-realm/vms/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
		})
		svr = httptest.NewServer(mux)
		r := NewVMResource().(*vmResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		plan := makePlan(ctx, sch, &vmResourceModel{
			BlockID: types.StringValue("block-1"), ProductID: types.StringValue("prod-1"),
			NetworkID: types.StringValue("net-1"), ImageID: types.StringValue("img-1"),
			TemplateID: types.StringNull(), Name: types.StringValue("test-vm"),
			Description: types.StringNull(), DiskSize: types.Int64Value(20),
			UserData: types.StringValue("secret"),
			ID:       types.StringUnknown(), IPv4: types.StringUnknown(), IPv6: types.StringUnknown(),
			Status: types.StringUnknown(), PowerState: types.StringUnknown(),
			CreatedAt: types.StringUnknown(), UpdatedAt: types.StringUnknown(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)

		Expect(resp.Diagnostics.HasError()).To(BeTrue())
		var m vmResourceModel
		Expect(resp.State.Get(ctx, &m)).To(BeEmpty())
		Expect(m.ID.ValueString()).To(Equal(fixedVM.ID))
		Expect(m.Name.ValueString()).To(Equal("test-vm"))
		Expect(m.IPv4.IsNull()).To(BeTrue())
		Expect(m.Status.IsNull()).To(BeTrue())
	})

	It("object storage user: keeps id and create-only credentials when waiting fails", func() {
		created := osmodel.User{
			ID: "osuser-1", Name: "test-user", AccessKey: "AKPARTIAL", SecretKey: "SKPARTIAL",
			Status: osmodel.StatusReady, CreatedAt: fixedTime, UpdatedAt: fixedTime,
		}
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/test-realm/users/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusCreated, created)
		})
		mux.HandleFunc("GET /v1/test-realm/users/{id}/", func(w http.ResponseWriter, _ *http.Request) {
			respondJSON(w, http.StatusNotFound, commonmodel.APIError{Type: "not_found"})
		})
		svr = httptest.NewServer(mux)
		r := NewObjectStorageUserResource().(*objectStorageUserResource)
		r.client = newClientFromURL(svr.URL)
		sch := resourceSchema(ctx, r)

		plan := makePlan(ctx, sch, &objectStorageUserResourceModel{
			ID: types.StringUnknown(), Name: types.StringValue("test-user"), Description: types.StringNull(),
			DistrictID: types.StringValue("district-1"), UserID: types.StringUnknown(),
			Status: types.StringUnknown(), CreatedAt: types.StringUnknown(), UpdatedAt: types.StringUnknown(),
			AccessKey: types.StringUnknown(), SecretKey: types.StringUnknown(),
		})
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)

		Expect(resp.Diagnostics.HasError()).To(BeTrue())
		var id, ak, sk types.String
		Expect(resp.State.GetAttribute(ctx, path.Root("id"), &id)).To(BeEmpty())
		Expect(resp.State.GetAttribute(ctx, path.Root("access_key"), &ak)).To(BeEmpty())
		Expect(resp.State.GetAttribute(ctx, path.Root("secret_key"), &sk)).To(BeEmpty())
		Expect(id.ValueString()).To(Equal("osuser-1"))
		Expect(ak.ValueString()).To(Equal("AKPARTIAL"))
		Expect(sk.ValueString()).To(Equal("SKPARTIAL"))
	})
})
