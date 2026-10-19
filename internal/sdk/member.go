package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/organization/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// MemberClient is the interface used by provider member resource handlers.
type MemberClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.Member], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.Member, error)
	Create(ctx context.Context, object *model.MemberRequest) (*model.Member, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedMemberRequest) (*model.Member, error)
	Delete(ctx context.Context, id string) error
}
