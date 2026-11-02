#!/usr/bin/env bash
# Builds the Terraform provider registry documents for one release and
# attaches them to the GitHub Release. dl.<domain> serves the registry
# protocol from these assets (services/packages in eos/eos):
#   <prefix>/tf/<namespace>/<type>/versions              -> terraform-registry-versions.json (latest release)
#   <prefix>/tf/<namespace>/<type>/<ver>/download/<os>/<arch>
#                                                        -> terraform-registry-download-<os>_<arch>.json (release v<ver>)
# The versions document is cumulative: the previous release's list plus this
# version. The download documents point to this release's zip, SHA256SUMS and
# signature on GitHub and carry the public signing key.
#
# Usage: tf-registry.sh <tag> <dist-dir> <provider-name>
#   provider-name: archive prefix, e.g. terraform-provider-eoscloud
# Env:   GH_TOKEN, GITHUB_REPOSITORY, GPG_FINGERPRINT
set -euo pipefail

tag="$1"
dist="$2"
provider="$3"
version="${tag#v}"
protocols='["6.0"]'
base="https://github.com/${GITHUB_REPOSITORY}/releases/download/${tag}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# goreleaser writes one checksum file per release, <project>_<version>_SHA256SUMS.
# No `| head` here or below: under pipefail, head closing the pipe early kills
# the writer with SIGPIPE (exit 141). Take the first line in the shell instead.
sums="$(cd "$dist" && find . -maxdepth 1 -name "*_${version}_SHA256SUMS" -printf '%f\n')"
sums="${sums%%$'\n'*}"
if [ -z "$sums" ] || [ ! -f "$dist/$sums.sig" ]; then
  echo "missing *_${version}_SHA256SUMS or its signature in ${dist}" >&2
  exit 1
fi

key_id="$(gpg --with-colons --list-keys "$GPG_FINGERPRINT" | awk -F: '/^pub/ {print $5; exit}')"
armor="$(gpg --armor --export "$GPG_FINGERPRINT")"

# One download document per zip in SHA256SUMS.
platforms='[]'
out="$work/out"
mkdir -p "$out"
while read -r sha file; do
  case "$file" in
    "${provider}_${version}_"*.zip) ;;
    *) continue ;;
  esac
  osarch="${file#"${provider}_${version}_"}"
  osarch="${osarch%.zip}"
  os="${osarch%%_*}"
  arch="${osarch#*_}"
  jq -n \
    --argjson protocols "$protocols" \
    --arg os "$os" --arg arch "$arch" --arg filename "$file" \
    --arg download_url "${base}/${file}" \
    --arg shasums_url "${base}/${sums}" \
    --arg shasums_signature_url "${base}/${sums}.sig" \
    --arg shasum "$sha" --arg key_id "$key_id" --arg ascii_armor "$armor" \
    '{protocols: $protocols, os: $os, arch: $arch, filename: $filename,
      download_url: $download_url, shasums_url: $shasums_url,
      shasums_signature_url: $shasums_signature_url, shasum: $shasum,
      signing_keys: {gpg_public_keys: [{key_id: $key_id, ascii_armor: $ascii_armor}]}}' \
    > "$out/terraform-registry-download-${os}_${arch}.json"
  platforms="$(jq -c --arg os "$os" --arg arch "$arch" '. + [{os: $os, arch: $arch}]' <<<"$platforms")"
done < "$dist/$sums"

if [ "$platforms" = '[]' ]; then
  echo "no ${provider} zip files listed in ${sums}" >&2
  exit 1
fi

# Previous versions document: the newest other release that has one.
prev="$(gh api "repos/${GITHUB_REPOSITORY}/releases" --paginate \
  --jq ".[] | select(.draft | not) | select(.tag_name != \"${tag}\") | select(any(.assets[]; .name == \"terraform-registry-versions.json\")) | .tag_name")"
prev="${prev%%$'\n'*}"
if [ -n "$prev" ]; then
  echo "previous versions document: ${prev}"
  gh release download "$prev" --repo "$GITHUB_REPOSITORY" --dir "$work/prev" \
    --pattern terraform-registry-versions.json
  previous="$(cat "$work/prev/terraform-registry-versions.json")"
else
  echo "no previous versions document, starting fresh"
  previous='{"versions": []}'
fi

jq --arg version "$version" --argjson protocols "$protocols" --argjson platforms "$platforms" \
  '.versions = ([.versions[] | select(.version != $version)]
                + [{version: $version, protocols: $protocols, platforms: $platforms}])' \
  <<<"$previous" > "$out/terraform-registry-versions.json"

gh release upload "$tag" --repo "$GITHUB_REPOSITORY" --clobber "$out"/terraform-registry-*.json
echo "attached registry documents to ${tag}:"
ls -1 "$out"
