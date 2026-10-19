package provider

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osmodel "go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	sdkmocks "go.eoscloud.io/terraform-provider-eoscloud/internal/sdk/mocks"
	"go.uber.org/mock/gomock"
)

// fixedBucketTime is a stable timestamp for bucket fixtures.
var fixedBucketTime = time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

// fakeBucketFull returns a Bucket with the given ID in "ready" status.
func fakeBucketFull(id string, quota int) *osmodel.Bucket {
	return &osmodel.Bucket{
		ID:         id,
		Name:       "test-bucket",
		ProductID:  "prod-1",
		DistrictID: "dist-1",
		Quota:      quota,
		Status:     osmodel.StatusReady,
		CreatedAt:  fixedBucketTime,
		UpdatedAt:  fixedBucketTime,
	}
}

// newBucketTestCtx wires a MockClient with a MockOSBucketClient and returns a
// configured objectStorageBucketResource.
type bucketHandlerCtx struct {
	ctrl   *gomock.Controller
	client *sdkmocks.MockClient
	bucket *sdkmocks.MockOSBucketClient
	res    *objectStorageBucketResource
}

func newBucketHandlerCtx(t *testing.T) *bucketHandlerCtx {
	t.Helper()
	ctrl, client := newMockClient(t)
	bucket := sdkmocks.NewMockOSBucketClient(ctrl)
	client.EXPECT().OSBucket().Return(bucket).AnyTimes()

	ctx := context.Background()
	r := NewObjectStorageBucketResource()
	configuredResource(t, ctx, r.(resource.ResourceWithConfigure), client)

	return &bucketHandlerCtx{
		ctrl:   ctrl,
		client: client,
		bucket: bucket,
		res:    r.(*objectStorageBucketResource),
	}
}

// ─── Create happy path ────────────────────────────────────────────────────────

func TestObjectStorageBucketCreate_HappyPath(t *testing.T) {
	withFastPoll(t)

	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	created := fakeBucketFull("bkt-1", 1_000_000_000)

	tc.bucket.EXPECT().
		Create(gomock.Any(), &osmodel.BucketRequest{
			Name:       "test-bucket",
			ProductID:  "prod-1",
			DistrictID: "dist-1",
			Quota:      1_000_000_000,
		}).
		Return(created, nil)
	// waitForStatus calls Get once to confirm ready
	tc.bucket.EXPECT().
		Get(gomock.Any(), "bkt-1", gomock.Nil()).
		Return(created, nil).
		AnyTimes()

	r := tc.res
	plan := makePlanT(ctx, r, &objectStorageBucketResourceModel{
		ID:          types.StringNull(),
		Name:        types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(1_000_000_000),
		Status:      types.StringNull(),
		CreatedAt:   types.StringNull(),
		UpdatedAt:   types.StringNull(),
	})
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema}}

	r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Create returned unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state objectStorageBucketResourceModel
	resp.State.Get(ctx, &state) //nolint:errcheck
	if state.ID.ValueString() != "bkt-1" {
		t.Errorf("state.ID = %q, want %q", state.ID.ValueString(), "bkt-1")
	}
	if state.Quota.ValueInt64() != 1_000_000_000 {
		t.Errorf("state.Quota = %d, want %d", state.Quota.ValueInt64(), 1_000_000_000)
	}
}

// ─── Update: positive quota delta ────────────────────────────────────────────

func TestObjectStorageBucketUpdate_PositiveDelta(t *testing.T) {
	withFastPoll(t)

	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	oldQuota := 1_000_000_000
	newQuota := 2_000_000_000
	bucketID := "bkt-2"

	afterPatch := fakeBucketFull(bucketID, oldQuota)
	afterGrow := fakeBucketFull(bucketID, newQuota)

	// UpdatePartial called first (description patch)
	tc.bucket.EXPECT().
		UpdatePartial(gomock.Any(), bucketID, &osmodel.PatchedBucketRequest{}).
		Return(afterPatch, nil)
	// waitForStatus after patch
	tc.bucket.EXPECT().
		Get(gomock.Any(), bucketID, gomock.Nil()).
		Return(afterPatch, nil).
		Times(1)
	// Grow called with *string ID and new quota
	tc.bucket.EXPECT().
		Grow(gomock.Any(), ptrEqStr(bucketID), &osmodel.BucketGrowRequest{Quota: newQuota}).
		Return(afterGrow, nil)
	// waitForStatus after grow — first returns old quota, then new quota
	tc.bucket.EXPECT().
		Get(gomock.Any(), bucketID, gomock.Nil()).
		Return(afterGrow, nil).
		AnyTimes()

	r := tc.res
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)

	planModel := &objectStorageBucketResourceModel{
		ID:          types.StringValue(bucketID),
		Name:        types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(int64(newQuota)),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	}
	stateModel := &objectStorageBucketResourceModel{
		ID:          types.StringValue(bucketID),
		Name:        types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(int64(oldQuota)),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	}

	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, planModel) //nolint:errcheck
	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, stateModel) //nolint:errcheck
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}

	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Update returned unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got objectStorageBucketResourceModel
	resp.State.Get(ctx, &got) //nolint:errcheck
	if got.Quota.ValueInt64() != int64(newQuota) {
		t.Errorf("state.Quota = %d, want %d", got.Quota.ValueInt64(), newQuota)
	}
}

// ─── Update: zero quota delta (Grow must NOT be called) ──────────────────────

func TestObjectStorageBucketUpdate_ZeroDelta(t *testing.T) {
	withFastPoll(t)

	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	quota := 1_000_000_000
	bucketID := "bkt-3"
	b := fakeBucketFull(bucketID, quota)

	tc.bucket.EXPECT().
		UpdatePartial(gomock.Any(), bucketID, &osmodel.PatchedBucketRequest{}).
		Return(b, nil)
	tc.bucket.EXPECT().
		Get(gomock.Any(), bucketID, gomock.Nil()).
		Return(b, nil).
		AnyTimes()
	// Grow must NOT be called
	tc.bucket.EXPECT().Grow(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

	r := tc.res
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)

	m := &objectStorageBucketResourceModel{
		ID: types.StringValue(bucketID), Name: types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(int64(quota)),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	}
	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, m) //nolint:errcheck
	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, m) //nolint:errcheck
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}

	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Update returned unexpected diagnostics: %v", resp.Diagnostics)
	}
}

// ─── Update: negative quota delta (Grow must NOT be called; plan modifier blocks replace) ───

func TestObjectStorageBucketUpdate_NegativeDelta(t *testing.T) {
	withFastPoll(t)

	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	bucketID := "bkt-4"
	oldQuota := 2_000_000_000
	newQuota := 1_000_000_000

	b := fakeBucketFull(bucketID, oldQuota)

	tc.bucket.EXPECT().
		UpdatePartial(gomock.Any(), bucketID, &osmodel.PatchedBucketRequest{}).
		Return(b, nil)
	tc.bucket.EXPECT().
		Get(gomock.Any(), bucketID, gomock.Nil()).
		Return(b, nil).
		AnyTimes()
	// Grow must NOT be called — shrink is blocked at plan time by bucketQuotaShrinkRequiresReplace
	tc.bucket.EXPECT().Grow(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

	r := tc.res
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)

	planModel := &objectStorageBucketResourceModel{
		ID: types.StringValue(bucketID), Name: types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(int64(newQuota)),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	}
	stateModel := &objectStorageBucketResourceModel{
		ID: types.StringValue(bucketID), Name: types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(int64(oldQuota)),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	}
	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, planModel) //nolint:errcheck
	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, stateModel) //nolint:errcheck
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: sch.Schema}}

	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Update returned unexpected diagnostics: %v", resp.Diagnostics)
	}
}

// ─── Delete happy path ────────────────────────────────────────────────────────

func TestObjectStorageBucketDelete_HappyPath(t *testing.T) {
	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	bucketID := "bkt-5"
	tc.bucket.EXPECT().Delete(gomock.Any(), bucketID).Return(nil)

	r := tc.res
	state := makeStateT(ctx, r, &objectStorageBucketResourceModel{
		ID: types.StringValue(bucketID), Name: types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(1_000_000_000),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	})

	resp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("Delete returned unexpected diagnostics: %v", resp.Diagnostics)
	}
}

// ─── Delete: SDK error propagates ────────────────────────────────────────────

func TestObjectStorageBucketDelete_SDKError(t *testing.T) {
	tc := newBucketHandlerCtx(t)
	ctx := context.Background()

	bucketID := "bkt-6"
	tc.bucket.EXPECT().Delete(gomock.Any(), bucketID).Return(errors.New("bucket locked"))

	r := tc.res
	state := makeStateT(ctx, r, &objectStorageBucketResourceModel{
		ID: types.StringValue(bucketID), Name: types.StringValue("test-bucket"),
		Description: types.StringNull(),
		ProductID:   types.StringValue("prod-1"),
		DistrictID:  types.StringValue("dist-1"),
		Quota:       types.Int64Value(1_000_000_000),
		Status:      types.StringValue(string(osmodel.StatusReady)),
		CreatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
		UpdatedAt:   types.StringValue(fixedBucketTime.Format(time.RFC3339)),
	})

	resp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostics error from SDK delete failure, got none")
	}
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// ptrEqStr is a gomock Matcher that asserts a *string argument dereferences to
// the expected value. This verifies the pointer-id quirk in Bucket.Grow.
func ptrEqStr(want string) gomock.Matcher {
	return &ptrStrMatcher{want: want}
}

type ptrStrMatcher struct{ want string }

func (m *ptrStrMatcher) Matches(x any) bool {
	p, ok := x.(*string)
	return ok && p != nil && *p == m.want
}

func (m *ptrStrMatcher) String() string {
	return "is *string pointing to " + m.want
}
