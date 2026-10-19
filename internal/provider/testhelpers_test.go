package provider

import (
	"context"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
	sdkmocks "go.eoscloud.io/terraform-provider-eoscloud/internal/sdk/mocks"
	"go.uber.org/mock/gomock"
)

// newMockClient returns a fresh gomock controller and a MockClient.
func newMockClient(t *testing.T) (*gomock.Controller, *sdkmocks.MockClient) {
	t.Helper()
	ctrl := gomock.NewController(t)
	return ctrl, sdkmocks.NewMockClient(ctrl)
}

// configuredResource wires sdkClient into res via res.Configure() and returns res.
func configuredResource(t *testing.T, ctx context.Context, res resource.ResourceWithConfigure, sdkClient sdk.Client) resource.ResourceWithConfigure {
	t.Helper()
	cresp := &resource.ConfigureResponse{}
	res.Configure(ctx, resource.ConfigureRequest{ProviderData: sdkClient}, cresp)
	if cresp.Diagnostics.HasError() {
		t.Fatalf("Configure failed: %v", cresp.Diagnostics)
	}
	return res
}

// makePlanT builds a tfsdk.Plan from a schema + value for use in standard tests.
func makePlanT(ctx context.Context, r resource.Resource, val any) tfsdk.Plan {
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	plan := tfsdk.Plan{Schema: sch.Schema}
	plan.Set(ctx, val) //nolint:errcheck
	return plan
}

// makeStateT builds a tfsdk.State from a schema + value for use in standard tests.
func makeStateT(ctx context.Context, r resource.Resource, val any) tfsdk.State {
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	state := tfsdk.State{Schema: sch.Schema}
	state.Set(ctx, val) //nolint:errcheck
	return state
}

// withFastPoll sets overridePollInterval for the duration of a test.
func withFastPoll(t *testing.T) {
	t.Helper()
	prev := overridePollInterval
	overridePollInterval = time.Millisecond
	t.Cleanup(func() { overridePollInterval = prev })
}
