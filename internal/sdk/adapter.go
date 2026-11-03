package sdk

import (
	eoscloud "go.eoscloud.io/go-eoscloud/eoscloud"
)

// clientAdapter wraps a *eoscloud.Client and satisfies [Client].
// Each accessor returns the corresponding upstream field directly; the
// upstream concrete types implicitly satisfy our per-resource interfaces.
type clientAdapter struct {
	c *eoscloud.Client
}

// Wrap returns a [Client] backed by c. c must not be nil.
func Wrap(c *eoscloud.Client) Client {
	return &clientAdapter{c: c}
}

func (a *clientAdapter) VM() VMClient                   { return a.c.Compute.VM }
func (a *clientAdapter) VMSnapshot() VMSnapshotClient   { return a.c.Compute.VMSnapshot }
func (a *clientAdapter) VMTemplate() VMTemplateClient   { return a.c.Compute.VMTemplate }
func (a *clientAdapter) VMImage() VMImageClient         { return a.c.Compute.VMImage }
func (a *clientAdapter) Network() NetworkClient         { return a.c.Compute.Network }
func (a *clientAdapter) Volume() VolumeClient           { return a.c.Compute.Volume }
func (a *clientAdapter) ACL() ACLClient                 { return a.c.Compute.ACL }
func (a *clientAdapter) ACLRule() ACLRuleClient         { return a.c.Compute.ACLRule }
func (a *clientAdapter) PublicIP() PublicIPClient       { return a.c.Compute.PublicIP }
func (a *clientAdapter) PortForward() PortForwardClient { return a.c.Compute.Forward }
func (a *clientAdapter) Block() BlockClient             { return a.c.Compute.Block }
func (a *clientAdapter) District() DistrictClient       { return a.c.Compute.District }
func (a *clientAdapter) VMGroups() VMGroupClient        { return a.c.Compute.VMGroup }
func (a *clientAdapter) OSUser() OSUserClient           { return a.c.ObjectStorage.User }
func (a *clientAdapter) OSBucket() OSBucketClient       { return a.c.ObjectStorage.Bucket }
func (a *clientAdapter) OSDistrict() OSDistrictClient   { return a.c.ObjectStorage.District }
func (a *clientAdapter) OSBucketProduct() OSBucketProductClient {
	return a.c.ObjectStorage.BucketProduct
}
func (a *clientAdapter) LoadBalancer() LoadBalancerClient {
	return a.c.Compute.LoadBalancer
}
func (a *clientAdapter) VMProduct() VMProductClient { return a.c.Compute.VMProduct }
func (a *clientAdapter) VolumeProduct() VolumeProductClient {
	return a.c.Compute.VolumeProduct
}
func (a *clientAdapter) PublicIPProduct() PublicIPProductClient {
	return a.c.Compute.PublicIPProduct
}
func (a *clientAdapter) LoadBalancerProduct() LoadBalancerProductClient {
	return a.c.Compute.LoadBalancerProduct
}
func (a *clientAdapter) PeeringGroups() PeeringGroupClient {
	return a.c.Compute.PeeringGroup
}

func (a *clientAdapter) Realm() RealmClient   { return a.c.Organization.Realm }
func (a *clientAdapter) Member() MemberClient { return a.c.Organization.Member }
func (a *clientAdapter) ClientCredential() ClientCredentialClient {
	return a.c.Organization.ClientCredential
}

// compile-time check
var _ Client = (*clientAdapter)(nil)
