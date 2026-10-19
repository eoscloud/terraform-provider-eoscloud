package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// DistrictClient is the interface used by provider compute district datasource handlers.
type DistrictClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.District], error)
}
