package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// BlockClient is the interface used by provider block datasource handlers.
type BlockClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Block], error)
}
