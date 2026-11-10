#!/usr/bin/env bash
# Publishes an internal build on the internal forge (Gitea API):
#   - a prerelease <tag> with the archives and the checksums
#   - every .deb in the Debian registry of the owner, distribution trixie,
#     component <component>
# Usage: internal-release.sh <tag> <component> <dist dir>
# Env: GITHUB_SERVER_URL, GITHUB_REPOSITORY, GITHUB_REPOSITORY_OWNER,
#      GITHUB_SHA (set by the runner), INTERNAL_TOKEN (write access).
set -euo pipefail

tag="$1"
component="$2"
dist="$3"
api="${GITHUB_SERVER_URL}/api/v1"
auth=(-H "Authorization: token ${INTERNAL_TOKEN}")

if [ -z "${INTERNAL_TOKEN:-}" ]; then
  echo "::error::INTERNAL_TOKEN is not set"
  exit 1
fi

shopt -s nullglob
assets=("$dist"/*.tar.gz "$dist"/*.zip "$dist"/*.rpm "$dist"/*.apk "$dist"/*.pkg.tar.zst "$dist"/*_SHA256SUMS)
debs=("$dist"/*.deb)

# The release creates the tag at GITHUB_SHA if it does not exist yet (main
# builds). Prerelease tags exist already and keep their commit.
# Tags are restricted to [A-Za-z0-9.-] by the workflow, so plain printf
# builds valid JSON (no jq on the runner).
body="$(printf '{"tag_name":"%s","target_commitish":"%s","name":"%s","prerelease":true,"body":"Internal build, not published."}' \
  "$tag" "$GITHUB_SHA" "$tag")"
# The forge returns the release as one line of JSON that also holds other ids
# (author, assets). The release id is the first one. Match it in bash: a pipe
# into grep/head would either print every id (grep -o -m 1 counts lines, not
# matches) or risk SIGPIPE under pipefail.
response="$(
  curl -fsS "${auth[@]}" -H 'Content-Type: application/json' --data "$body" \
    "${api}/repos/${GITHUB_REPOSITORY}/releases"
)"
if [[ ! $response =~ \"id\":([0-9]+) ]]; then
  echo "::error::no release id in the response" >&2
  exit 1
fi
release_id="${BASH_REMATCH[1]}"
echo "release ${tag}: id ${release_id}"

for f in "${assets[@]}"; do
  curl -fsS -o /dev/null "${auth[@]}" -F "attachment=@${f}" \
    "${api}/repos/${GITHUB_REPOSITORY}/releases/${release_id}/assets?name=$(basename "$f")"
  echo "asset $(basename "$f")"
done

for f in "${debs[@]}"; do
  curl -fsS -o /dev/null "${auth[@]}" --upload-file "$f" \
    "${GITHUB_SERVER_URL}/api/packages/${GITHUB_REPOSITORY_OWNER}/debian/pool/trixie/${component}/upload"
  echo "deb $(basename "$f") -> trixie/${component}"
done
