package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// OSUserClient is the interface used by provider object storage account resource handlers.
type OSUserClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.User], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.User, error)
	Create(ctx context.Context, object *model.UserRequest) (*model.User, error)
	Update(ctx context.Context, id string, object *model.PatchedUserRequest) (*model.User, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedUserRequest) (*model.User, error)
	Delete(ctx context.Context, id string) error
}
