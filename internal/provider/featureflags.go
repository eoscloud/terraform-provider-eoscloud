package provider

import (
	"context"

	"github.com/open-feature/go-sdk/openfeature"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/featureflag"
)

// loadBalancerFlagKey matches the flag key eosctl uses for the same feature,
// though each binds it to its own env var.
const loadBalancerFlagKey = "features.compute.loadbalancer"

const loadBalancerEnvVar = "EOS_FEATURES_COMPUTE_LOADBALANCER"

const peeringGroupsFlagKey = "features.compute.network.peering"

const peeringGroupsEnvVar = "EOS_FEATURES_COMPUTE_NETWORK_PEERING"

func init() {
	err := openfeature.SetProviderAndWait(featureflag.NewEnvProvider(map[string]string{
		loadBalancerFlagKey:  loadBalancerEnvVar,
		peeringGroupsFlagKey: peeringGroupsEnvVar,
	}))
	if err != nil {
		panic(err)
	}
}

var featureFlagClient = openfeature.NewClient("terraform-provider-eoscloud")

// loadBalancerEnabled reports whether the load-balancer feature flag is enabled.
func loadBalancerEnabled(ctx context.Context) bool {
	enabled, _ := featureFlagClient.BooleanValue(ctx, loadBalancerFlagKey, false, openfeature.EvaluationContext{})
	return enabled
}

func peeringGroupsEnabled(ctx context.Context) bool {
	enabled, _ := featureFlagClient.BooleanValue(ctx, peeringGroupsFlagKey, false, openfeature.EvaluationContext{})
	return enabled
}
