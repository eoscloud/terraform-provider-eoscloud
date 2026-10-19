package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/object_storage/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// OSBucketClient is the interface used by provider object storage bucket resource handlers.
type OSBucketClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Bucket], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.Bucket, error)
	Create(ctx context.Context, object *model.BucketRequest) (*model.Bucket, error)
	Update(ctx context.Context, id string, object *model.PatchedBucketRequest) (*model.Bucket, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedBucketRequest) (*model.Bucket, error)
	Delete(ctx context.Context, id string) error
	Grow(ctx context.Context, id *string, object *model.BucketGrowRequest) (*model.Bucket, error)
	RecoverPolicy(ctx context.Context, id *string) (*model.Bucket, error)
}
