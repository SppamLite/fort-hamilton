#!/usr/bin/env bash
# Run from the pinned verifier checkout. Only the candidate's public data is used.
set -euo pipefail
export LC_ALL=C

if (( $# != 3 )); then
    echo 'Usage: assemble-apt-pages.sh OUT CANDIDATE PUBLIC_KEYRING' >&2
    exit 2
fi
out=${1:?missing site path}
candidate=$(realpath -es -- "${2:?missing candidate checkout}")
keyring=$(realpath -es -- "${3:?missing trusted public keyring}")
channel=$candidate/metadata/testing
sources=$channel/fort-hamilton-testing.sources
dist=$channel/dists/trixie
repo=SppamLite/fort-hamilton
fail() { echo "APT Pages: $*" >&2; exit 1; }
[[ ! -e $out && ! -L $out ]] || fail "output already exists: $out"

# Reject symlinks in intermediate directories as well as the files themselves.
for file in "$keyring" "$sources" "$dist"/{Release,InRelease,Release.gpg,main/binary-amd64/Packages{,.gz}} \
    "$candidate"/docs/{index.html,fort.css,fort-editor.png}; do
    [[ -f $file && $(realpath -e -- "$file") == "$file" ]] || fail "expected a regular file: $file"
done
check_pin() {
    local hash
    [[ $2 =~ ^[0-9a-f]{64}$ ]] || fail "invalid SHA-256 pin for $1"
    hash=$(sha256sum < "$1")
    [[ ${hash%% *} == "$2" ]] || fail "digest mismatch: $1"
}
check_pin "$keyring" "${APT_KEYRING_SHA256:?missing public keyring pin}"
check_pin "$sources" "${APT_SOURCES_SHA256:?missing bootstrap pin}"
check_pin "$dist/Release" "${APT_RELEASE_SHA256:?missing approved Release pin}"
grep -Fxq 'URIs: https://sppamlite.github.io/fort-hamilton/apt/testing/' "$sources" || fail 'expected the public HTTPS testing repository'

# Authenticate the release and fixed index paths before making any network request.
expected=("$dist" "$keyring" "${APT_SIGNER:?missing signer}" "${APT_TAG:?missing tag}" "${APT_COMMIT:?missing commit}" testing)
asset=$(bash scripts/verify-apt-promotion.sh "${expected[@]}")
release=$(gh release view "$APT_TAG" --repo "$repo" --json isDraft,isImmutable,isPrerelease,assets \
    --jq 'select(.isImmutable and (.isDraft | not)) | .isPrerelease, (.assets[].name | select(endswith(".deb")))')
prerelease=false
if [[ $APT_TAG == *-rc.* ]]; then prerelease=true; fi
[[ $release == "$prerelease"$'\n'"$asset" ]] || fail 'expected an immutable release and the signed Debian asset'

work=$(mktemp -d -- "$(dirname -- "$out")/.fort-assembly.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
gh release download "$APT_TAG" --repo "$repo" --dir "$work" --pattern "$asset"
bash scripts/stage-apt-pages.sh "$work/site" "$sources" "$APT_SOURCES_SHA256" \
    "${expected[@]}" "$work/$asset" "$candidate"
check_pin "$work/site/apt/testing/dists/trixie/Release" "$APT_RELEASE_SHA256"
mv -Tn -- "$work/site" "$out"
[[ ! -e $work/site ]] || fail "output already exists: $out"
