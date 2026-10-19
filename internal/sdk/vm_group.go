package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// VMGroupClient is the interface used by provider VM group resource handlers.
type VMGroupClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.VMGroup], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.VMGroup, error)
	Create(ctx context.Context, object *model.VMGroupRequest) (*model.VMGroup, error)
	Update(ctx context.Context, id string, object *model.PatchedVMGroupRequest) (*model.VMGroup, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedVMGroupRequest) (*model.VMGroup, error)
	Delete(ctx context.Context, id string) error
	AddMember(ctx context.Context, id *string, input *model.VMGroupMemberRequest) (*model.VMGroup, error)
	RemoveMember(ctx context.Context, id *string, input *model.VMGroupMemberRequest) (*model.VMGroup, error)
}
