package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// VMProductClient is the interface used by provider product datasource handlers for VM products.
type VMProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.VMProduct], error)
}

// VolumeProductClient is the interface used by provider product datasource handlers for volume products.
type VolumeProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.VolumeProduct], error)
}

// PublicIPProductClient is the interface used by provider product datasource handlers for public IP products.
type PublicIPProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.PublicIPProduct], error)
}

// LoadBalancerProductClient is the interface used by provider product datasource handlers for load balancer products.
type LoadBalancerProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.LoadBalancerProduct], error)
}
