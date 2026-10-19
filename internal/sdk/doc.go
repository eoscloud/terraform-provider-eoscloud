// Package sdk defines narrow interfaces over the go-eoscloud client so that
// Terraform provider resources and datasources can be written against interfaces
// rather than concrete types.
//
// # Adapter pattern
//
// [Wrap] converts a *eoscloud.Client into the [Client] interface by returning
// a thin adapter whose per-resource accessor methods return the upstream
// resource fields directly. Because the upstream resource types (e.g.
// vm.APIClient, network.APIClient) already expose exactly the methods we
// mirror in each per-resource interface, the upstream concrete types satisfy
// our interfaces implicitly — the adapter never wraps them.
//
// # Escape hatch
//
// The current adapter does not expose a Raw() accessor to the underlying
// *eoscloud.Client. A Raw() method may be added in a future phase if call
// sites require direct client access.
package sdk
