#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
tag=${VERSION:-}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
    echo 'Set VERSION to a release tag such as v0.4.0-rc.2.' >&2
    exit 1
fi
if [[ -n ${APT_DEB:-} ]]; then
    echo 'Do not set APT_DEB for a release check. This test downloads the published package.' >&2
    exit 1
fi
if ! commit=$(git rev-parse --quiet --verify "refs/tags/$tag^{commit}"); then
    echo "No local commit for $tag. Check the release tag before retrying." >&2
    exit 1
fi
cosign=${COSIGN:-cosign}
if ! command -v -- "$cosign" >/dev/null; then
    echo 'Install Cosign 3 or set COSIGN to its executable path.' >&2
    exit 1
fi
repo=SppamLite/fort-hamilton
identity="https://github.com/$repo/.github/workflows/build-release.yml@refs/tags/$tag"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

asset=$(gh release view "$tag" --repo "$repo" --json isDraft,isImmutable,assets \
    --jq 'select(.isImmutable and (.isDraft | not)) | .assets[].name | select(endswith(".deb"))')
version=${tag#v}
if [[ $asset != "fort-hamilton_${version/-/.}_amd64.deb" ]]; then
    echo "Expected one matching Debian package on immutable release $tag." >&2
    exit 1
fi
export APT_DEB="$work/$asset"
gh release download "$tag" --repo "$repo" --dir "$work" --pattern "$asset" \
    --pattern SHA256SUMS --pattern SHA256SUMS.sigstore.json --pattern provenance.json
gh release verify-asset "$tag" "$APT_DEB" --repo "$repo"
"$cosign" verify-blob --bundle "$work/SHA256SUMS.sigstore.json" \
    --certificate-identity "$identity" --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$work/SHA256SUMS"
# Match the verified manifest exactly without opening any paths supplied by it.
checksum=$(cd "$work" && sha256sum "$asset")
if [[ $(grep -Fxc -- "$checksum" "$work/SHA256SUMS") != 1 ]]; then
    echo "Expected the exact checksum for $asset once in SHA256SUMS." >&2
    exit 1
fi
gh attestation verify "$APT_DEB" --bundle "$work/provenance.json" --repo "$repo" \
    --deny-self-hosted-runners --cert-identity "$identity" --source-ref "refs/tags/$tag" \
    --source-digest "$commit" --predicate-type https://slsa.dev/provenance/v1

bash scripts/check-apt-repo.sh "$image" "$tag" "$commit"
