//go:build generate

// Package sdk contains go:generate directives for mock generation.
// Run via: go generate ./internal/sdk/...
// Or via:  make generate
//
// mockgen is declared as a module tool via the go.mod `tool` directive
// (Go 1.24+), so `go tool mockgen` resolves to the pinned version.
package sdk

//go:generate go tool mockgen -source=acl.go          -destination=mocks/acl_mock.go          -package=mocks
//go:generate go tool mockgen -source=acl_rule.go     -destination=mocks/acl_rule_mock.go     -package=mocks
//go:generate go tool mockgen -source=block.go        -destination=mocks/block_mock.go        -package=mocks
//go:generate go tool mockgen -source=client.go       -destination=mocks/client_mock.go       -package=mocks
//go:generate go tool mockgen -source=client_credential.go -destination=mocks/client_credential_mock.go -package=mocks
//go:generate go tool mockgen -source=district.go     -destination=mocks/district_mock.go     -package=mocks
//go:generate go tool mockgen -source=loadbalancer.go -destination=mocks/loadbalancer_mock.go -package=mocks
//go:generate go tool mockgen -source=member.go       -destination=mocks/member_mock.go       -package=mocks
//go:generate go tool mockgen -source=realm.go        -destination=mocks/realm_mock.go        -package=mocks
//go:generate go tool mockgen -source=network.go      -destination=mocks/network_mock.go      -package=mocks
//go:generate go tool mockgen -source=peering_group.go -destination=mocks/peering_group_mock.go -package=mocks
//go:generate go tool mockgen -source=os_bucket.go    -destination=mocks/os_bucket_mock.go    -package=mocks
//go:generate go tool mockgen -source=os_bucket_product.go -destination=mocks/os_bucket_product_mock.go -package=mocks
//go:generate go tool mockgen -source=os_district.go  -destination=mocks/os_district_mock.go  -package=mocks
//go:generate go tool mockgen -source=os_user.go      -destination=mocks/os_user_mock.go      -package=mocks
//go:generate go tool mockgen -source=port_forward.go -destination=mocks/port_forward_mock.go -package=mocks
//go:generate go tool mockgen -source=product.go      -destination=mocks/product_mock.go      -package=mocks
//go:generate go tool mockgen -source=public_ip.go    -destination=mocks/public_ip_mock.go    -package=mocks
//go:generate go tool mockgen -source=vm.go           -destination=mocks/vm_mock.go           -package=mocks
//go:generate go tool mockgen -source=vm_group.go     -destination=mocks/vm_group_mock.go     -package=mocks
//go:generate go tool mockgen -source=vm_image.go     -destination=mocks/vm_image_mock.go     -package=mocks
//go:generate go tool mockgen -source=vm_snapshot.go  -destination=mocks/vm_snapshot_mock.go  -package=mocks
//go:generate go tool mockgen -source=vm_template.go  -destination=mocks/vm_template_mock.go  -package=mocks
//go:generate go tool mockgen -source=volume.go       -destination=mocks/volume_mock.go       -package=mocks
