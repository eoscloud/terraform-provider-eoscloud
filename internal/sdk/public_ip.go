package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// PublicIPClient is the interface used by provider public IP resource handlers.
type PublicIPClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.PublicIP], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.PublicIP, error)
	Create(ctx context.Context, object *model.PublicIPRequest) (*model.PublicIP, error)
	Update(ctx context.Context, id string, object *model.PatchedPublicIPRequest) (*model.PublicIP, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedPublicIPRequest) (*model.PublicIP, error)
	Delete(ctx context.Context, id string) error
	Attach(ctx context.Context, id *string, input *model.PublicIPAttachRequest) (*model.PublicIP, error)
	Detach(ctx context.Context, id *string) (*model.PublicIP, error)
}
