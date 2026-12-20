#!/usr/bin/env bash
set -euo pipefail

if [[ ${1:-} != --verify-only ]] || (( $# > 2 )); then
    echo 'Usage: check-apt-release.sh --verify-only [CLOUDSMITH_DEB]' >&2
    exit 2
fi
tag=${VERSION:-}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
    echo 'Set VERSION to a published final tag such as v0.7.0.' >&2
    exit 1
fi
channel=${CHANNEL-stable}
if [[ $channel != stable ]]; then
    echo 'Cloudsmith has one stable repository. Omit CHANNEL or set it to stable.' >&2
    exit 1
fi
if [[ $tag == *-rc.* ]]; then
    echo 'Release candidates cannot enter the stable channel.' >&2
    exit 1
fi
if [[ -n ${APT_DEB:-} ]]; then
    echo 'Do not set APT_DEB. Release verification downloads the published package.' >&2
    exit 1
fi
if ! commit=$(git rev-parse --quiet --verify "refs/tags/$tag^{commit}"); then
    echo "No local commit for $tag. Check the release tag before retrying." >&2
    exit 1
fi
asset=fort-hamilton_${tag#v}_amd64.deb
if [[ ! -f dist/$asset || ! -f dist/SHA256SUMS ]]; then
    echo "Expected the original dist/$asset and dist/SHA256SUMS. Do not rebuild for promotion." >&2
    exit 1
fi
checksum=$(cd dist && sha256sum "$asset")
digest=${checksum%% *}
# Check just the expected filename, never paths supplied by a manifest.
if ! awk -v name="$asset" -v expected="$checksum" '
    $2 == name { count++; if ($0 != expected) bad=1 }
    END { exit bad || count != 1 }' dist/SHA256SUMS; then
    echo "Expected the exact checksum for $asset once in dist/SHA256SUMS." >&2
    exit 1
fi
repo=SppamLite/fort-hamilton

work=$(mktemp -d -t fort-apt.XXXXXXXX)
stage=download
cleanup() {
    local status=$?
    if (( status != 0 )) && [[ -f $work/integrity.log ]]; then
        printf 'Failed during %s (exit %s). SHA-256 on cleanup, not a retry:\n' "$stage" "$status" >> "$work/integrity.log"
        for file in "$work"/*.deb; do
            if [[ -f $file ]]; then sha256sum -- "$file" >> "$work/integrity.log" || true; fi
        done
        echo "APT release check failed. Treat the files in $work as untrusted. See integrity.log." >&2
    else
        rm -rf -- "$work"
    fi
}
trap cleanup EXIT

release=$(gh release view "$tag" --repo "$repo" --json isDraft,isImmutable,isPrerelease,assets \
    --jq 'select(.isImmutable and (.isDraft | not)) | .isPrerelease, (.assets[].name | select(endswith(".deb")))')
if [[ $release != $'false\n'"$asset" ]]; then
    echo "Expected an immutable release matching $tag, its prerelease status and exactly one Debian package." >&2
    exit 1
fi
remote=$(gh api "repos/$repo/commits/refs/tags/$tag" --jq .sha)
if [[ $remote != "$commit" ]]; then
    echo "GitHub tag $tag does not match local commit $commit." >&2
    exit 1
fi

printf '%s %s %s\nLocal: %s\n' "$tag" "$commit" "$channel" "$checksum" > "$work/integrity.log"
gh release download "$tag" --repo "$repo" --dir "$work" --pattern "$asset" --pattern SHA256SUMS
stage='release checksums'
cmp dist/SHA256SUMS "$work/SHA256SUMS" || { echo 'GitHub and local SHA256SUMS differ.' >&2; exit 1; }
check_download() {
    local hash
    stage="$1 package comparison"
    hash=$(sha256sum < "$2")
    printf '%s SHA256: %s\n' "$1" "${hash%% *}" >> "$work/integrity.log"
    if [[ ${hash%% *} != "$digest" ]]; then
        echo "$1 package SHA256 mismatch: expected $digest, got ${hash%% *}." >&2
        exit 1
    fi
}
check_download GitHub "$work/$asset"
if (( $# == 2 )); then
    [[ -f $2 ]] || { echo 'Expected a downloaded Cloudsmith .deb file.' >&2; exit 1; }
    check_download Cloudsmith "$2"
fi
cat "$work/integrity.log"
