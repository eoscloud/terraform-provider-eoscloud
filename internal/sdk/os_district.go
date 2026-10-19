package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// OSDistrictClient is the interface used by provider object storage district handlers.
type OSDistrictClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.District], error)
}
