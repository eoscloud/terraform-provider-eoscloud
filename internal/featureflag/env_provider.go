// Package featureflag provides an OpenFeature provider backed by
// environment variables.
package featureflag

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/open-feature/go-sdk/openfeature"
)

// EnvProvider resolves boolean flags from environment variables bound via
// NewEnvProvider. Only BooleanEvaluation is meaningfully implemented; the
// other Evaluation methods just satisfy openfeature.FeatureProvider.
type EnvProvider struct {
	bindings map[string]string
}

var _ openfeature.FeatureProvider = (*EnvProvider)(nil)

// NewEnvProvider returns an EnvProvider using bindings (flag key -> env var name).
func NewEnvProvider(bindings map[string]string) *EnvProvider {
	return &EnvProvider{bindings: bindings}
}

func (p *EnvProvider) Metadata() openfeature.Metadata {
	return openfeature.Metadata{Name: "env-provider"}
}

func (p *EnvProvider) Hooks() []openfeature.Hook { return nil }

func (p *EnvProvider) BooleanEvaluation(_ context.Context, flag string, defaultValue bool, _ openfeature.FlattenedContext) openfeature.BoolResolutionDetail {
	envVar, ok := p.bindings[flag]
	if !ok {
		return openfeature.BoolResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("flag %q is not bound to an environment variable", flag)),
				Reason:          openfeature.ErrorReason,
			},
		}
	}

	raw, set := os.LookupEnv(envVar)
	if !set {
		return openfeature.BoolResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("environment variable %q is not set", envVar)),
				Reason:          openfeature.ErrorReason,
			},
		}
	}

	val, err := strconv.ParseBool(raw)
	if err != nil {
		return openfeature.BoolResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewParseErrorResolutionError(fmt.Sprintf("environment variable %q: %s", envVar, err)),
				Reason:          openfeature.ErrorReason,
			},
		}
	}

	return openfeature.BoolResolutionDetail{
		Value:                    val,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason},
	}
}

func (p *EnvProvider) StringEvaluation(_ context.Context, flag string, defaultValue string, _ openfeature.FlattenedContext) openfeature.StringResolutionDetail {
	return openfeature.StringResolutionDetail{
		Value: defaultValue,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
			ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("flag %q: string flags are not supported by env-provider", flag)),
			Reason:          openfeature.ErrorReason,
		},
	}
}

func (p *EnvProvider) FloatEvaluation(_ context.Context, flag string, defaultValue float64, _ openfeature.FlattenedContext) openfeature.FloatResolutionDetail {
	return openfeature.FloatResolutionDetail{
		Value: defaultValue,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
			ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("flag %q: float flags are not supported by env-provider", flag)),
			Reason:          openfeature.ErrorReason,
		},
	}
}

func (p *EnvProvider) IntEvaluation(_ context.Context, flag string, defaultValue int64, _ openfeature.FlattenedContext) openfeature.IntResolutionDetail {
	return openfeature.IntResolutionDetail{
		Value: defaultValue,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
			ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("flag %q: int flags are not supported by env-provider", flag)),
			Reason:          openfeature.ErrorReason,
		},
	}
}

func (p *EnvProvider) ObjectEvaluation(_ context.Context, flag string, defaultValue any, _ openfeature.FlattenedContext) openfeature.InterfaceResolutionDetail {
	return openfeature.InterfaceResolutionDetail{
		Value: defaultValue,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
			ResolutionError: openfeature.NewFlagNotFoundResolutionError(fmt.Sprintf("flag %q: object flags are not supported by env-provider", flag)),
			Reason:          openfeature.ErrorReason,
		},
	}
}
