package sdk

import (
	"context"
	"net/url"

	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
	"go.eoscloud.io/go-eoscloud/pkg/api"
)

// VMClient is the interface used by provider VM resource handlers.
type VMClient interface {
	List(ctx context.Context, filter url.Values) (*api.Page[model.ListVM], error)
	Get(ctx context.Context, id string, filter url.Values) (*model.VMDetail, error)
	Create(ctx context.Context, object *model.VMRequest) (*model.VMDetail, error)
	Update(ctx context.Context, id string, object *model.PatchedVMRequest) (*model.VMDetail, error)
	UpdatePartial(ctx context.Context, id string, object *model.PatchedVMRequest) (*model.VMDetail, error)
	Delete(ctx context.Context, id string) error
	PowerOn(ctx context.Context, id *string, input *model.VMPowerActionRequest) (*model.VMDetail, error)
	PowerOff(ctx context.Context, id *string, input *model.VMPowerActionRequest) (*model.VMDetail, error)
	ForcePowerOff(ctx context.Context, id *string, input *model.VMPowerActionRequest) (*model.VMDetail, error)
	Reboot(ctx context.Context, id *string, input *model.VMPowerActionRequest) (*model.VMDetail, error)
	Upscale(ctx context.Context, id *string, input *model.VMUpscaleRequest) (*model.VMDetail, error)
	ChangeNetwork(ctx context.Context, id *string, input *model.VMChangeNetworkRequest) (*model.VMDetail, error)
}
