package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// LoadBalancerClient is the interface used by provider load balancer resource handlers.
type LoadBalancerClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.LoadBalancer], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.LoadBalancer, error)
	Create(ctx context.Context, object *model.LoadBalancerRequest) (*model.LoadBalancer, error)
	Update(ctx context.Context, id string, object *model.LoadBalancerRequest) (*model.LoadBalancer, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedLoadBalancerRequest) (*model.LoadBalancer, error)
	Delete(ctx context.Context, id string) error
}
