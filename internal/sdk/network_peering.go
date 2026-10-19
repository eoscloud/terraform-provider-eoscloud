package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

type NetworkPeeringClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.NetworkPeering], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.NetworkPeering, error)
	Create(ctx context.Context, object *model.NetworkPeeringRequest) (*model.NetworkPeering, error)
	Update(ctx context.Context, id string, object *model.PatchedNetworkPeeringRequest) (*model.NetworkPeering, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedNetworkPeeringRequest) (*model.NetworkPeering, error)
	Delete(ctx context.Context, id string) error
	AddMember(ctx context.Context, id *string, input *model.NetworkPeeringMemberRequest) (*model.NetworkPeering, error)
	RemoveMember(ctx context.Context, id *string, input *model.NetworkPeeringMemberRequest) (*model.NetworkPeering, error)
}
