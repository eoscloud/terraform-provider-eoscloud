# Terraform Provider for eos cloud

[![CI](https://github.com/eoscloud/terraform-provider-eoscloud/actions/workflows/ci.yaml/badge.svg)](https://github.com/eoscloud/terraform-provider-eoscloud/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/eoscloud/terraform-provider-eoscloud)](https://github.com/eoscloud/terraform-provider-eoscloud/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

A Terraform/OpenTofu provider for managing [eos cloud](https://eoscloud.io) infrastructure.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0 or [OpenTofu](https://opentofu.org/) >= 1.6
- Go >= 1.27 (only to build from source)

## Installation

The provider is published on the Terraform Registry and the OpenTofu
Registry. Declare it and run `terraform init` (or `tofu init`):

```hcl
terraform {
  required_providers {
    eoscloud = {
      source = "eoscloud/eoscloud"
    }
  }
}
```

Every [release](https://github.com/eoscloud/terraform-provider-eoscloud/releases)
also has the provider archives with `SHA256SUMS` and its signature
`SHA256SUMS.sig`.

## Building

```shell
go build -o terraform-provider-eoscloud .
```

The binary `terraform-provider-eoscloud` will be placed in the current directory.

### Local development build

To try a locally built provider against a real Terraform configuration without
publishing it to a registry, use Terraform's `dev_overrides` mechanism.

1. Build the binary:

   ```shell
   go build -o terraform-provider-eoscloud .
   ```

2. Add a `dev_overrides` block to your Terraform CLI config file
   (`~/.terraformrc` on macOS/Linux, `%APPDATA%\terraform.rc` on Windows),
   pointing at the directory containing the freshly built binary:

   ```hcl
   provider_installation {
     dev_overrides {
       "eoscloud/eoscloud" = "/absolute/path/to/terraform-provider-eoscloud"
     }
     direct {}
   }
   ```

3. In your test module, declare the provider as usual:

   ```hcl
   terraform {
     required_providers {
       eoscloud = {
         source = "eoscloud/eoscloud"
       }
     }
   }
   ```

4. Run `terraform plan` / `terraform apply` directly — do **not** run
   `terraform init`. Terraform will print a warning indicating that the
   override is in effect and use the local binary.

To switch back to the released provider, remove the `dev_overrides` block.
Rebuild the binary (`go build -o terraform-provider-eoscloud .`) after any
code change to pick it up.

## Provider Configuration

```hcl
provider "eoscloud" {
  # Authentication — choose one of the methods below (in precedence order).

  # Option 1: static bearer token
  token = "my-api-token"        # or EOSCLOUD_TOKEN env var

  # Option 2: OAuth2 client credentials
  client_id     = "my-client-id"      # or EOS_CLIENT_ID env var
  client_secret = "my-client-secret"  # or EOS_CLIENT_SECRET env var

  # Option 3: cached device-flow token (written by `eosctl login`)
  # No configuration needed — the provider reads from ~/.config/eosctl/tokens automatically.
  # Override the directory with token_store_dir or EOS_TOKEN_STORE_DIR env var.

  domain = "eoscloud.io"        # Optional: domain name of the eos cloud instance (or EOS_BASE_DOMAIN env var)
}
```

### Authentication

The provider selects an authentication method in the following precedence order:

1. **Static bearer token** — set `token` or the `EOSCLOUD_TOKEN` environment variable.
2. **OAuth2 client credentials** — set `client_id` + `client_secret` (or the `EOS_CLIENT_ID` / `EOS_CLIENT_SECRET` environment variables).
3. **Cached device-flow token** — if neither of the above is configured, the provider reads the token cached by `eosctl login` or `eoscloud-mcp` from `$XDG_CONFIG_HOME/eosctl/tokens` (override with `token_store_dir` or `EOS_TOKEN_STORE_DIR`; see [Configuration directory](#configuration-directory)). Interactive device flow is **never** triggered from Terraform — only existing cached tokens are consumed. If the cached token is expired and has no refresh token, the provider fails with an actionable error.

> **Trust the domain.** The bearer token and the client secret are sent to
> `auth.<domain>` and `<service>.<domain>`, so `domain` (or `EOS_BASE_DOMAIN`)
> must point at an instance you trust. It must be a bare hostname such as
> `eoscloud.io`: no scheme, port, path or userinfo.

#### Token caching in client-credentials mode

With client credentials, the provider caches the access token it obtains so
later runs can reuse it. The token is stored in the OS keyring (service name
`terraform-provider-eoscloud`) or, when no keyring is available, as a file in
the token store directory (`token_store_dir` / `EOS_TOKEN_STORE_DIR`, default
`$XDG_CONFIG_HOME/eosctl/tokens`). The SDK has no in-memory-only option. On
shared CI runners, point `EOS_TOKEN_STORE_DIR` at an ephemeral directory that
is removed after the job, so tokens do not outlive it.

| Argument | Type | Required | Description |
|---|---|---|---|
| `token` | string | no | Bearer token for API authentication. Falls back to the `EOSCLOUD_TOKEN` environment variable |
| `client_id` | string | no | OAuth2 client ID for client credentials flow. Falls back to `EOS_CLIENT_ID` |
| `client_secret` | string | no | OAuth2 client secret for client credentials flow. Falls back to `EOS_CLIENT_SECRET` |
| `token_store_dir` | string | no | Directory for cached tokens (device-flow tokens, and client-credentials access tokens when no OS keyring is available). Falls back to `EOS_TOKEN_STORE_DIR`, then `$XDG_CONFIG_HOME/eosctl/tokens` |
| `domain` | string | no | Domain name of the eos cloud instance. Falls back to `EOS_BASE_DOMAIN` env var. Defaults to `eoscloud.io`. Must be a bare hostname; credentials are sent to it, so only use a trusted domain |

### Configuration directory

The provider resolves the token store the same way `eosctl` does, following the
[XDG Base Directory Specification](https://specifications.freedesktop.org/basedir-spec/latest/)
on **every** platform — including macOS and Windows, so that one documented
layout applies everywhere and both tools agree on where a cached login lives:

| | Token store |
|---|---|
| `XDG_CONFIG_HOME` set | `$XDG_CONFIG_HOME/eosctl/tokens` |
| `XDG_CONFIG_HOME` unset | `~/.config/eosctl/tokens` |

A relative `XDG_CONFIG_HOME` is ignored, as the specification requires. The
directory is created with mode `0700` and the token files with `0600`.

#### Migration from the pre-XDG layout

Earlier releases kept the token store outside the XDG directories. On startup
the provider moves a store still sitting at one of those locations to the
current one, newest first:

1. `<os.UserConfigDir>/eosctl/tokens` (e.g. `~/Library/Application Support/eosctl/tokens` on macOS)
2. `<os.UserConfigDir>/.eosctl/tokens`
3. `~/.eosctl/tokens` — the provider's own previous default

The move happens only when the current location does not exist yet; once it
does, the legacy paths are left untouched and ignored. A completed move is
reported to the Terraform log (visible with `TF_LOG=WARN`). `eosctl` performs
the same migration — whichever tool runs first wins, and the other finds
nothing to do. Nothing here is fatal: a migration that cannot complete leaves
the legacy files in place and logs why.

## Resources

### `eoscloud_network`

Manages a private network within a block.

```hcl
resource "eoscloud_network" "example" {
  block_id    = "block-id"
  name        = "my-network"
  description = "My private network"
  v4_prefix   = "10.0.0.0/24"
  acl_ids     = [eoscloud_acl.example.id]
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `block_id` | string | yes | no | Block (availability zone) ID |
| `name` | string | yes | no | Network name |
| `description` | string | no | yes | Network description |
| `v4_prefix` | string | no | no | IPv4 CIDR prefix |
| `v6_prefix` | string | no | no | IPv6 CIDR prefix |
| `acl_ids` | list(string) | no | yes | List of ACL IDs to attach |

**Computed:** `id`, `status`, `dns_zone`, `created_at`, `updated_at`

---

### `eoscloud_acl`

Manages an Access Control List (ACL).

```hcl
resource "eoscloud_acl" "example" {
  block_id    = "block-id"
  name        = "my-acl"
  description = "My ACL"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `block_id` | string | yes | no | Block ID |
| `name` | string | yes | no | ACL name |
| `description` | string | no | yes | ACL description |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_acl_rule`

Manages a rule within an ACL.

```hcl
resource "eoscloud_acl_rule" "allow_http" {
  acl_id            = eoscloud_acl.example.id
  action            = "allow"
  protocol          = "tcp"
  sources           = ["0.0.0.0/0"]
  destination_ports = ["80", "443"]
  description       = "Allow inbound HTTP/HTTPS"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `acl_id` | string | yes | no | Parent ACL ID |
| `name` | string | no | yes | Rule name |
| `action` | string | no | yes | Rule action: `allow` or `drop` |
| `protocol` | string | no | yes | Protocol: `tcp`, `udp`, `icmp4`, `icmp6`, or `any` |
| `sources` | list(string) | no | yes | Source IP ranges |
| `destinations` | list(string) | no | yes | Destination IP ranges |
| `source_ports` | list(string) | no | yes | Source port ranges |
| `destination_ports` | list(string) | no | yes | Destination port ranges |
| `icmp_type` | string | no | yes | ICMP type (for ICMP protocols) |
| `icmp_code` | string | no | yes | ICMP code (for ICMP protocols) |
| `description` | string | no | yes | Rule description |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_vm`

Manages a Virtual Machine.

```hcl
resource "eoscloud_vm" "example" {
  block_id    = "block-id"
  product_id  = "product-id"
  network_id  = eoscloud_network.example.id
  image_id    = "image-id"
  name        = "my-vm"
  description = "My virtual machine"
  disk_size   = 20000
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `block_id` | string | yes | no | Block (availability zone) ID |
| `product_id` | string | yes | no | Product (size/flavor) ID |
| `network_id` | string | yes | yes | Network ID to attach the VM to |
| `image_id` | string | no | no | VM image ID to boot from (mutually exclusive with `template_id`) |
| `template_id` | string | no | no | Template ID to create from (mutually exclusive with `image_id`) |
| `name` | string | yes | no | VM name |
| `description` | string | no | yes | VM description |
| `disk_size` | number | yes | no | Root disk size in MB |
| `user_data` | string | no | no | Raw cloud-init user data applied at first boot (base64-encoded by the provider) |

> `user_data` is marked sensitive, so Terraform hides it in plan output, but it
> is still stored in the state file in plaintext. Store state in an encrypted
> backend and restrict access to it; do not put long-lived secrets in user data.

**Computed:** `id`, `ipv4`, `ipv6`, `status`, `power_state`, `created_at`, `updated_at`

---

### `eoscloud_volume`

Manages a standalone block storage volume.

```hcl
resource "eoscloud_volume" "example" {
  block_id    = "block-id"
  name        = "my-volume"
  description = "My data volume"
  capacity    = 50000
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `block_id` | string | yes | no | Block ID |
| `name` | string | yes | yes | Volume name |
| `description` | string | no | yes | Volume description |
| `capacity` | number | yes | yes | Volume size in MB (can only grow) |

**Computed:** `id`, `label`, `root_disk`, `vm_id`, `status`, `created_at`, `updated_at`

`label` is the serial the block device is given when the volume is attached to a VM (e.g. `incus_<name>`, with dashes in the name doubled).

---

### `eoscloud_volume_attachment`

Attaches a volume to a VM.

```hcl
resource "eoscloud_volume_attachment" "example" {
  volume_id = eoscloud_volume.example.id
  vm_id     = eoscloud_vm.example.id
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `volume_id` | string | yes | Volume ID |
| `vm_id` | string | yes | VM ID to attach the volume to |

Changing either field destroys and recreates the attachment.

---

### `eoscloud_public_ip`

Allocates a public IP address on a network.

```hcl
resource "eoscloud_public_ip" "example" {
  network_id  = eoscloud_network.example.id
  ip_family   = 4
  description = "Web server IP"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `network_id` | string | yes | no | Network ID |
| `ip_family` | number | yes | no | IP address family: `4` for IPv4, `6` for IPv6 |
| `description` | string | no | yes | Public IP description |

**Computed:** `id`, `ip`, `default`, `vm_id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_public_ip_attachment`

Attaches a public IP to a VM.

```hcl
resource "eoscloud_public_ip_attachment" "example" {
  public_ip_id = eoscloud_public_ip.example.id
  vm_id        = eoscloud_vm.example.id
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `public_ip_id` | string | yes | Public IP ID |
| `vm_id` | string | yes | VM ID to attach the public IP to |

Changing either field destroys and recreates the attachment.

---

### `eoscloud_port_forward`

Manages a port forwarding rule on a network.

```hcl
resource "eoscloud_port_forward" "example" {
  network_id        = eoscloud_network.example.id
  listener_id       = eoscloud_public_ip.example.id
  protocol          = "tcp"
  source_ports      = ["8080"]
  destination_ports = ["80"]
  target            = "10.0.0.10"
  description       = "Forward 8080 to internal web server"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `network_id` | string | yes | no | Network ID |
| `listener_id` | string | yes | no | Public IP (listener) ID |
| `name` | string | no | yes | Rule name |
| `protocol` | string | yes | yes | Protocol: `tcp` or `udp` |
| `source_ports` | list(string) | no | yes | Incoming port ranges on the public IP |
| `destination_ports` | list(string) | no | yes | Target port ranges on the VM |
| `target` | string | yes | yes | Forwarding target |
| `description` | string | no | yes | Rule description |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_load_balancer`

Manages a load balancer that distributes traffic to a target group.

```hcl
resource "eoscloud_load_balancer" "example" {
  name              = "my-load-balancer"
  protocol          = "tcp"
  source_ports      = ["80", "443"]
  destination_ports = ["8080", "8443"]
  district_id       = "district-id"
  target_group_id   = "target-group-id"
  ip_family         = 4
  description       = "Public entry point for the web tier"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `name` | string | yes | yes | Load balancer name |
| `protocol` | string | yes | yes | Protocol: `tcp` or `udp` |
| `source_ports` | list(string) | no | yes | Incoming port ranges on the listener |
| `destination_ports` | list(string) | no | yes | Target port ranges on the target group |
| `district_id` | string | yes | no | District (availability zone) ID |
| `target_group_id` | string | yes | no | Target group that receives the traffic |
| `ip_family` | number | yes | no | IP address family: `4` or `6` |
| `description` | string | no | yes | Load balancer description |

**Computed:** `id`, `listener`, `product_id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_vm_group`

Manages a group of VMs within a district.

```hcl
resource "eoscloud_vm_group" "example" {
  district_id = "district-id"
  name        = "web-servers"
  description = "Web tier"
  vm_ids      = [eoscloud_vm.example.id]
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `district_id` | string | yes | no | District (availability zone) ID |
| `name` | string | yes | yes | VM group name |
| `description` | string | no | yes | VM group description |
| `vm_ids` | list(string) | no | yes | IDs of the VMs that belong to the group |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_peering_group`

Manages a peering group that connects networks within a district.

```hcl
resource "eoscloud_peering_group" "example" {
  district_id = "district-id"
  name        = "backend-peering"
  description = "Peers the app and database networks"
  network_ids = [eoscloud_network.app.id, eoscloud_network.db.id]
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `district_id` | string | yes | no | District (availability zone) ID |
| `name` | string | yes | yes | Peering group name |
| `description` | string | no | yes | Peering group description |
| `network_ids` | set(string) | no | yes | IDs of the networks that belong to the group |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_snapshot`

Creates a VM snapshot. All fields are immutable; changes destroy and recreate the snapshot.

```hcl
resource "eoscloud_snapshot" "example" {
  vm_id = eoscloud_vm.example.id
  name  = "my-snapshot"
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `vm_id` | string | yes | ID of the VM to snapshot |
| `name` | string | yes | Snapshot name |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_template`

Creates a VM template from an existing VM. All fields are immutable; changes destroy and recreate the template.

```hcl
resource "eoscloud_template" "example" {
  vm_id       = eoscloud_vm.example.id
  name        = "my-template"
  description = "Golden image template"
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `vm_id` | string | yes | ID of the VM to create the template from |
| `name` | string | yes | Template name |
| `description` | string | no | Template description |

**Computed:** `id`, `block_id`, `image_id`, `disk_size`, `status`, `created_at`, `updated_at`

---

### `eoscloud_object_storage_bucket`

Manages an object storage bucket.

```hcl
data "eoscloud_object_storage_districts" "all" {}
data "eoscloud_object_storage_bucket_products" "all" {}

resource "eoscloud_object_storage_bucket" "example" {
  district_id = data.eoscloud_object_storage_districts.all.districts[0].id
  product_id  = [for p in data.eoscloud_object_storage_bucket_products.all.products : p.id if p.active][0]
  name        = "my-bucket"
  description = "Application assets"
  quota       = 10000
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `district_id` | string | yes | no | Object storage district ID |
| `product_id` | string | yes | no | Bucket product (storage tier) ID |
| `name` | string | yes | no | Bucket name |
| `description` | string | no | yes | Bucket description |
| `quota` | number | yes | yes | Storage quota in MB (can only grow; decreasing it recreates the bucket) |

**Computed:** `id`, `status`, `created_at`, `updated_at`

---

### `eoscloud_object_storage_user`

Manages an object storage user, the S3 credential-bearing principal. Creating one returns an access key / secret key pair.

```hcl
resource "eoscloud_object_storage_user" "example" {
  district_id = data.eoscloud_object_storage_districts.all.districts[0].id
  name        = "app-user"
  description = "S3 credentials for the application"
}
```

| Argument | Type | Required | Mutable | Description |
|---|---|---|---|---|
| `district_id` | string | yes | no | Object storage district ID |
| `name` | string | yes | no | User name |
| `description` | string | no | yes | User description |

**Computed:** `id`, `user_id`, `access_key`, `secret_key` (sensitive, only returned by the API on creation; not populated on import), `status`, `created_at`, `updated_at`

---

### `eoscloud_realm`

Manages a realm within an eos cloud organization.

```hcl
resource "eoscloud_realm" "example" {
  name            = "my-realm"
  organization_id = "org-12345"
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `name` | string | yes | Name of the realm |
| `organization_id` | string | yes | ID of the organization the realm belongs to (forces replacement) |

**Computed:** `id`, `grid`, `status`

---

### `eoscloud_member`

Manages a member (identity assignment) within an eos cloud organization realm.

```hcl
resource "eoscloud_member" "example" {
  realm_id    = eoscloud_realm.example.id
  identity_id = "identity-12345"
  roles       = ["realm:viewer"]
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `realm_id` | string | yes | ID of the realm the member is assigned to (forces replacement) |
| `identity_id` | string | yes | ID of the identity to add as a member (forces replacement) |
| `roles` | list(string) | yes | Roles assigned to the member within the realm |

**Computed:** `id`, `email`, `firstname`, `lastname`

---

### `eoscloud_client_credential`

Manages an OAuth2 client-credentials grant for an eos cloud organization or realm.

```hcl
resource "eoscloud_client_credential" "example" {
  name            = "my-service-account"
  assignment_id   = eoscloud_realm.example.id
  assignment_type = "realm"
  roles           = ["realm:viewer"]
  expires_at      = "2027-01-01T00:00:00Z"
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `name` | string | yes | Name of the client credential |
| `assignment_id` | string | yes | ID of the organization or realm the credential is assigned to (forces replacement) |
| `assignment_type` | string | yes | Assignment target type: `organization` or `realm` (forces replacement) |
| `roles` | list(string) | no | Roles granted to the client credential |
| `expires_at` | string | yes | RFC3339 timestamp at which the credential expires (forces replacement) |

**Computed:** `id`, `secret` (sensitive, only returned by the API on creation), `created_at`, `updated_at`

---

## Data Sources

### `eoscloud_blocks`

Lists all available blocks (availability zones).

```hcl
data "eoscloud_blocks" "all" {}

output "block_ids" {
  value = [for b in data.eoscloud_blocks.all.blocks : b.id]
}
```

**Exported:** `blocks` — list of objects with `id`, `region_id`, `name`, `district`, `identifier`, `architecture`, `optimization`

---

### `eoscloud_block`

Looks up a single block by ID.

```hcl
data "eoscloud_block" "example" {
  id = "block-id"
}
```

**Exported:** `region_id`, `name`, `district`, `identifier`, `architecture`, `optimization`

---

### `eoscloud_districts` / `eoscloud_district`

Lists all compute districts (availability zones), or looks up a single one by ID.

```hcl
data "eoscloud_districts" "all" {}

data "eoscloud_district" "example" {
  id = "district-id"
}
```

**Exported:** `id`, `region_id`, `slug`, `datacenter` (the list variant exports them as `districts`)

---

### `eoscloud_vm_products` / `eoscloud_vm_product`

Lists all VM products (sizes), or looks up a single one by ID.

```hcl
data "eoscloud_vm_products" "all" {}

data "eoscloud_vm_product" "example" {
  id = "product-id"
}

output "amd64_4cpu" {
  value = [for p in data.eoscloud_vm_products.all.products : p.id if p.active && p.architecture == "amd64" && p.cpu_count == 4]
}
```

**Exported:** `id`, `name`, `description`, `active`, `block_ids`, `unit`, `weight`, `micro_credits_per_unit`, `architecture`, `optimization`, `cpu_count`, `ram_size`, `nic_speed` (the list variant exports them as `products`)

---

### `eoscloud_volume_products` / `eoscloud_volume_product`

Lists all volume products, or looks up a single one by ID.

**Exported:** `id`, `name`, `description`, `active`, `block_ids`, `unit`, `weight`, `micro_credits_per_unit`, `storage_type`, `iops_limit` (the list variant exports them as `products`)

---

### `eoscloud_public_ip_products` / `eoscloud_public_ip_product`

Lists all public IP products, or looks up a single one by ID.

**Exported:** `id`, `name`, `description`, `active`, `block_ids`, `unit`, `weight`, `micro_credits_per_unit`, `ip_family` (the list variant exports them as `products`)

---

### `eoscloud_load_balancer_products` / `eoscloud_load_balancer_product`

Lists all load balancer products, or looks up a single one by ID.

**Exported:** `id`, `name`, `description`, `active`, `block_ids`, `unit`, `weight`, `micro_credits_per_unit`, `ip_family` (the list variant exports them as `products`)

---

### `eoscloud_products` / `eoscloud_product` (deprecated)

Deprecated: use the typed product data sources above. Lists all compute products of every kind, or looks up a single one by ID. Results are aggregated from the typed product endpoints; `kind` is one of `vm`, `volume`, `ip`, `loadbalancer` and `product_data` is a JSON object with the kind-specific fields.

```hcl
data "eoscloud_products" "all" {}

data "eoscloud_product" "example" {
  id = "product-id"
}
```

**Exported:** `id`, `name`, `description`, `kind`, `unit`, `weight`, `micro_credits_per_unit`, `active`, `block_ids`, `product_data` (the list variant exports them as `products`)

---

### `eoscloud_object_storage_districts` / `eoscloud_object_storage_district`

Lists all object storage districts, or looks up a single one by ID.

```hcl
data "eoscloud_object_storage_districts" "all" {}

data "eoscloud_object_storage_district" "example" {
  id = "district-id"
}
```

**Exported:** `id`, `region_id`, `slug`, `block_storage_url` (the list variant exports them as `districts`)

---

### `eoscloud_object_storage_bucket_products` / `eoscloud_object_storage_bucket_product`

Lists all object storage bucket products, or looks up a single one by ID.

```hcl
data "eoscloud_object_storage_bucket_products" "all" {}

data "eoscloud_object_storage_bucket_product" "example" {
  id = "product-id"
}
```

**Exported:** `id`, `name`, `description`, `active`, `unit`, `weight`, `micro_credits_per_unit` (the list variant exports them as `products`)

---

### `eoscloud_object_storage_products` / `eoscloud_object_storage_product` (deprecated)

Deprecated: use `eoscloud_object_storage_bucket_products` / `eoscloud_object_storage_bucket_product` instead. Backed by the bucket products endpoint and exports the same attributes.

---

### `eoscloud_vm_images`

Lists all available VM images.

```hcl
data "eoscloud_vm_images" "all" {}

output "image_ids" {
  value = { for img in data.eoscloud_vm_images.all.vm_images : img.name => img.id }
}
```

**Exported:** `vm_images` — list of objects with `id`, `name`, `architecture`

---

### `eoscloud_vm_image`

Looks up a single VM image by ID.

```hcl
data "eoscloud_vm_image" "example" {
  id = "image-id"
}
```

**Exported:** `name`, `architecture`

---

### `eoscloud_network_public_ips`

Lists the public IPs of a network, including the default IPv4/IPv6 addresses the platform creates for it automatically.

```hcl
data "eoscloud_network_public_ips" "example" {
  network_id = eoscloud_network.example.id
}

output "default_ips" {
  value = [for ip in data.eoscloud_network_public_ips.example.public_ips : ip.ip if ip.default]
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `network_id` | string | yes | ID of the network to list public IPs for |

**Exported:** `public_ips` — list of objects with `id`, `network_id`, `ip`, `ip_family`, `default`, `vm_id`, `description`, `status`, `created_at`, `updated_at`

---

### `eoscloud_members`

Lists members assigned to an organization or realm.

```hcl
data "eoscloud_members" "example" {
  assignment_id   = "org-12345"
  assignment_type = "organization" # defaults to "organization"
}
```

| Argument | Type | Required | Description |
|---|---|---|---|
| `assignment_id` | string | yes | ID of the organization or realm to list members for |
| `assignment_type` | string | no | Assignment target type: `organization` or `realm`. Defaults to `organization` |

**Exported:** `members` — a list of objects with `id`, `assignment_id`, `assignment_type`, `identity_id`, `roles`, `email`, `firstname`, `lastname`

---

## Complete Example

```hcl
provider "eoscloud" {
  # Authentication via EOSCLOUD_TOKEN, EOS_CLIENT_ID/EOS_CLIENT_SECRET or a cached `eosctl login`.
}

data "eoscloud_blocks" "all" {}
data "eoscloud_districts" "all" {}
data "eoscloud_vm_products" "all" {}
data "eoscloud_vm_images" "all" {}

locals {
  block_id    = data.eoscloud_blocks.all.blocks[0].id
  district_id = data.eoscloud_districts.all.districts[0].id
  product_id  = [for p in data.eoscloud_vm_products.all.products : p.id if p.active][0]
  image_id    = [for i in data.eoscloud_vm_images.all.vm_images : i.id if i.name == "debian-12"][0]
}

resource "eoscloud_acl" "main" {
  block_id = local.block_id
  name     = "main-acl"
}

resource "eoscloud_acl_rule" "allow_ssh" {
  acl_id            = eoscloud_acl.main.id
  action            = "allow"
  protocol          = "tcp"
  sources           = ["0.0.0.0/0"]
  destination_ports = ["22"]
}

resource "eoscloud_network" "main" {
  block_id    = local.block_id
  name        = "main-network"
  v4_prefix   = "10.0.1.0/24"
  acl_ids     = [eoscloud_acl.main.id]
}

resource "eoscloud_vm" "web" {
  block_id   = local.block_id
  product_id = local.product_id
  network_id = eoscloud_network.main.id
  image_id   = local.image_id
  name       = "web-server"
  disk_size  = 20000
}

resource "eoscloud_public_ip" "web" {
  network_id = eoscloud_network.main.id
  ip_family  = 4
}

resource "eoscloud_public_ip_attachment" "web" {
  public_ip_id = eoscloud_public_ip.web.id
  vm_id        = eoscloud_vm.web.id
}

resource "eoscloud_load_balancer" "web" {
  name              = "web-lb"
  protocol          = "tcp"
  source_ports      = ["80", "443"]
  destination_ports = ["8080", "8443"]
  district_id       = local.district_id
  target_group_id   = "target-group-id"
  ip_family         = 4
}

output "web_public_ip" {
  value = eoscloud_public_ip.web.ip
}
```

## Contributing

Bug reports, feature requests and pull requests are welcome, see
[CONTRIBUTING.md](CONTRIBUTING.md). Please report security issues privately as
described in [SECURITY.md](SECURITY.md).

## License

Apache License 2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE).
