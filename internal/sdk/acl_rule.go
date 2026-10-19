package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// ACLRuleClient is the interface used by provider ACL rule resource handlers.
type ACLRuleClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.ACLRuleList], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.ACLRule, error)
	Create(ctx context.Context, object *model.ACLRuleRequest) (*model.ACLRule, error)
	Update(ctx context.Context, id string, object *model.ACLRuleRequest) (*model.ACLRule, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedACLRuleRequest) (*model.ACLRule, error)
	Delete(ctx context.Context, id string) error
}
