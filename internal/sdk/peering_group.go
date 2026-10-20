package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

type PeeringGroupClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.PeeringGroup], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.PeeringGroup, error)
	Create(ctx context.Context, object *model.PeeringGroupRequest) (*model.PeeringGroup, error)
	Update(ctx context.Context, id string, object *model.PeeringGroupRequest) (*model.PeeringGroup, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedPeeringGroupRequest) (*model.PeeringGroup, error)
	Delete(ctx context.Context, id string) error
	AddMember(ctx context.Context, id *string, input *model.PeeringGroupMemberRequest) (*model.PeeringGroup, error)
	RemoveMember(ctx context.Context, id *string, input *model.PeeringGroupMemberRequest) (*model.PeeringGroup, error)
}
