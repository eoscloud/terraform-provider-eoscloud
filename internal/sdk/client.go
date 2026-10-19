package sdk

// Client is the top-level interface that provider resources and datasources use
// to reach all compute and object-storage resources.
type Client interface {
	// Compute resources
	VM() VMClient
	VMSnapshot() VMSnapshotClient
	VMTemplate() VMTemplateClient
	VMImage() VMImageClient
	Network() NetworkClient
	Volume() VolumeClient
	ACL() ACLClient
	ACLRule() ACLRuleClient
	PublicIP() PublicIPClient
	PortForward() PortForwardClient
	LoadBalancer() LoadBalancerClient
	Block() BlockClient
	District() DistrictClient
	Product() ProductClient
	VMGroups() VMGroupClient
	NetworkPeerings() NetworkPeeringClient

	// Object storage resources
	OSUser() OSUserClient
	OSBucket() OSBucketClient
	OSDistrict() OSDistrictClient
	OSProduct() OSProductClient

	// Organization resources
	Realm() RealmClient
	Member() MemberClient
	ClientCredential() ClientCredentialClient
}
