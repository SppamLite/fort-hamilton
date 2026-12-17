#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
tag=${VERSION:-}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
    echo 'Set VERSION to a published tag such as v0.4.0-rc.4.' >&2
    exit 1
fi
channel=${CHANNEL-testing}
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
if [[ ${2:-} == --prepare-only ]]; then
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
cosign=${COSIGN:-cosign}
if ! command -v -- "$cosign" >/dev/null; then
    echo 'Install Cosign 3 or set COSIGN to its executable path.' >&2
    exit 1
fi
repo=SppamLite/fort-hamilton
identity="https://github.com/$repo/.github/workflows/build-release.yml@refs/tags/$tag"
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
version=${tag#v}
asset=fort-hamilton_${version/-/.}_amd64.deb
prerelease=false
if [[ $tag == *-rc.* ]]; then prerelease=true; fi
if [[ $release != "$prerelease"$'\n'"$asset" ]]; then
    echo "Expected an immutable release matching $tag, its prerelease status and exactly one Debian package." >&2
    exit 1
fi
# A later read can differ from the digest that gh rejected. Keep just the digest, not raw tool logs.
verify_gh() {
    gh "$@" 2>&1 | awk -v report="$work/integrity.log" -v stage="$stage" '
        { print }
        match($0, /sha256:[0-9a-f]{64}/) { print stage ": " substr($0, RSTART, RLENGTH) >> report }'
}
export APT_DEB="$work/$asset"
printf '%s %s %s\n' "$tag" "$commit" "$channel" > "$work/integrity.log"
gh release download "$tag" --repo "$repo" --dir "$work" --pattern "$asset" \
    --pattern SHA256SUMS --pattern SHA256SUMS.sigstore.json --pattern provenance.json
stage='release attestation'
stat -c 'Download: device=%d inode=%i links=%h size=%s' "$APT_DEB" >> "$work/integrity.log"
download=$(sha256sum < "$APT_DEB")
printf 'Download SHA256: %s\n' "${download%% *}" >> "$work/integrity.log"
verify_gh release verify-asset "$tag" "$APT_DEB" --repo "$repo"
stage='Cosign signature'
"$cosign" verify-blob --bundle "$work/SHA256SUMS.sigstore.json" \
    --certificate-identity "$identity" --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$work/SHA256SUMS"
# Match the verified manifest exactly without opening any paths supplied by it.
stage='signed checksum'
checksum=$(cd "$work" && sha256sum "$asset")
printf 'Manifest comparison: %s\n' "$checksum" >> "$work/integrity.log"
if [[ $(grep -Fxc -- "$checksum" "$work/SHA256SUMS") != 1 ]]; then
    echo "Expected the exact checksum for $asset once in SHA256SUMS." >&2
    exit 1
fi
digest=${checksum%% *}
if [[ $digest != "${download%% *}" ]]; then
    echo 'The package digest changed between download and manifest verification.' >&2
    exit 1
fi
stage='build provenance'
verify_gh attestation verify "$APT_DEB" --bundle "$work/provenance.json" --repo "$repo" \
    --deny-self-hosted-runners --cert-identity "$identity" --source-ref "refs/tags/$tag" \
    --source-digest "$commit" --predicate-type https://slsa.dev/provenance/v1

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
