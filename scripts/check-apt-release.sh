#!/usr/bin/env bash
set -euo pipefail

# --verify-only [CLOUDSMITH_DEB] compares bytes without building a repository.
image=${1:?missing Debian image or --verify-only}
if [[ $image == --verify-only ]] && (( $# > 2 )); then
    echo 'Usage: check-apt-release.sh --verify-only [CLOUDSMITH_DEB]' >&2
    exit 2
fi
tag=${VERSION:-}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
    echo 'Set VERSION to a published tag such as v0.4.0-rc.4.' >&2
    exit 1
fi
if [[ $image == --verify-only ]]; then
    channel=${CHANNEL-stable}
    if [[ $channel != stable ]]; then
        echo 'Cloudsmith has one stable repository. Omit CHANNEL or set it to stable.' >&2
        exit 1
    fi
else
    # Only the self-hosted fallback rehearses a testing channel.
    channel=${CHANNEL-testing}
fi
case $channel in
    testing) ;;
    stable)
        if [[ $tag == *-rc.* ]]; then
            echo 'Release candidates cannot enter the stable channel.' >&2
            exit 1
        fi
        ;;
    *) echo 'Set CHANNEL to testing or stable.' >&2; exit 1 ;;
esac
if [[ -n ${APT_DEB:-} ]]; then
    echo 'Do not set APT_DEB. Release verification downloads the published package.' >&2
    exit 1
fi
if ! commit=$(git rev-parse --quiet --verify "refs/tags/$tag^{commit}"); then
    echo "No local commit for $tag. Check the release tag before retrying." >&2
    exit 1
fi
if [[ $image != --verify-only && ${2:-} == --prepare-only ]]; then
    out=dist/apt-review
    if [[ $channel != testing ]]; then
        echo 'Unsigned preparation is limited to CHANNEL=testing.' >&2
        exit 1
    fi
    if [[ ! ${APT_COMMIT:-} =~ ^[0-9a-f]{40}$ || $APT_COMMIT != "$commit" ]]; then
        echo "Set APT_COMMIT to the independently reviewed full commit for $tag. It must match the local tag." >&2
        exit 1
    fi
    if [[ -e $out || -L $out ]]; then
        echo "Move $out aside before preparing another candidate." >&2
        exit 1
    fi
fi
version=${tag#v}
asset=fort-hamilton_${version/-/.}_amd64.deb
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
# This directory holds only public downloads and diagnostics. Signing uses a separate home.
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
prerelease=false
if [[ $tag == *-rc.* ]]; then prerelease=true; fi
if [[ $release != "$prerelease"$'\n'"$asset" ]]; then
    echo "Expected an immutable release matching $tag, its prerelease status and exactly one Debian package." >&2
    exit 1
fi
remote=$(gh api "repos/$repo/commits/refs/tags/$tag" --jq .sha)
if [[ $remote != "$commit" ]]; then
    echo "GitHub tag $tag does not match local commit $commit." >&2
    exit 1
fi
export APT_DEB="$work/$asset"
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
check_download GitHub "$APT_DEB"
if [[ $image == --verify-only ]]; then
    if (( $# == 2 )); then
        [[ -f $2 ]] || { echo 'Expected a downloaded Cloudsmith .deb file.' >&2; exit 1; }
        check_download Cloudsmith "$2"
    fi
    cat "$work/integrity.log"
    exit 0
fi

if [[ ${2:-} == --prepare-only ]]; then
    stage='unsigned preparation'
    bash scripts/build-apt-repo.sh "$image" "$work/repo" "$channel"
    bash scripts/prepare-apt-metadata.sh "$work/repo/dists/trixie" "$out" "$tag" "$commit" "$channel" \
        "$work/repo/pool/main/f/fort-hamilton/$asset" "$digest"
    echo "Unsigned review only: $out/dists/trixie. Stop for approval before signing."
    sha256sum "$out/dists/trixie/Release"
    exit 0
fi

stage='repository rehearsal'
# Keep the public progress report, not stderr from GnuPG, Podman or network tools.
bash scripts/check-apt-repo.sh "$image" "$tag" "$commit" "$channel" "${2:-}" "$digest" "$work" |
    tee -a "$work/integrity.log"
