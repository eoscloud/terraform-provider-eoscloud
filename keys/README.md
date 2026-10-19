# Release signing keys

This directory holds public keys used to verify release artifacts.

## `release-signing.asc`

GPG public key used to sign `SHA256SUMS` files attached to terraform-provider-eoscloud releases.

- Identity: `EOS Cloud Release Signing (terraform-provider-eoscloud) <builder@eoscloud.work>`
- Algorithm: RSA 4096
- Fingerprint: `5C26 695A 01CB 6CA3 404B  123A 4650 5035 80F8 B221`
- Long key ID: `4650503580F8B221`

Only the release workflow has access to the private key; it signs the
checksums of every release.

## Verifying a release

```sh
gpg --import keys/release-signing.asc
gpg --verify terraform-provider-eoscloud_<version>_SHA256SUMS.sig \
            terraform-provider-eoscloud_<version>_SHA256SUMS
sha256sum -c terraform-provider-eoscloud_<version>_SHA256SUMS
```
