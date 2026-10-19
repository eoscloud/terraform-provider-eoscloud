package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// ACLClient is the interface used by provider ACL resource handlers.
type ACLClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.ACL], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.ACL, error)
	Create(ctx context.Context, object *model.ACLRequest) (*model.ACL, error)
	Update(ctx context.Context, id string, object *model.ACLRequest) (*model.ACL, error)
	UpdatePartial(ctx context.Context, id string, object *model.ACLRequest) (*model.ACL, error)
	Delete(ctx context.Context, id string) error
}
