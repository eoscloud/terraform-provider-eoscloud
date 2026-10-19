package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/organization/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// RealmClient is the interface used by provider realm resource handlers.
type RealmClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Realm], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.Realm, error)
	Create(ctx context.Context, object *model.RealmRequest) (*model.Realm, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedRealmRequest) (*model.Realm, error)
	Delete(ctx context.Context, id string) error
}
