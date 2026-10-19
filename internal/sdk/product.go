package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// ProductClient is the interface used by provider product datasource handlers.
type ProductClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Product], error)
}
