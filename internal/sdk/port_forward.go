package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// PortForwardClient is the interface used by provider port forward resource handlers.
type PortForwardClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.PortForward], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.PortForward, error)
	Create(ctx context.Context, object *model.PortForwardRequest) (*model.PortForward, error)
	Update(ctx context.Context, id string, object *model.PortForwardRequest) (*model.PortForward, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedPortForwardRequest) (*model.PortForward, error)
	Delete(ctx context.Context, id string) error
}
