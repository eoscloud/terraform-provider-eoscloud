package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// OSProductClient is the interface used by provider object storage product handlers.
type OSProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Product], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.Product, error)
}
