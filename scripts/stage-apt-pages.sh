#!/usr/bin/env bash
# Assemble one channel from a public handoff. No signing home or network access needed.
set -euo pipefail
export LC_ALL=C

if (( $# != 10 && $# != 11 )); then
    echo 'Usage: stage-apt-pages.sh OUT SOURCES SOURCES_SHA256 DIST KEYRING SIGNER TAG COMMIT CHANNEL DEB [HOMEPAGE_CHECKOUT]' >&2
    exit 2
fi
out=$1
sources=$2
pin=$3
shift 3
# The next seven arguments follow verify-apt-promotion.sh's public interface.
dist=$1
channel=$6
deb=$7
homepage=${8:-.}
fail() { echo "APT Pages: $*" >&2; exit 1; }
[[ ! -e $out && ! -L $out ]] || fail "output already exists: $out"
[[ $pin =~ ^[0-9a-f]{64}$ ]] || fail 'invalid sources digest'
asset=$(bash scripts/verify-apt-promotion.sh "${@:1:6}")

# Keep incomplete output outside the site, on the same filesystem as the final rename.
work=$(mktemp -d -- "$(dirname -- "$out")/.fort-pages.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
stage=$(realpath -m -- "$work/site")
# Read docs/ from the candidate but never run its scripts.
homepage_script=$PWD/scripts/stage-homepage.sh
(cd -- "$homepage" && bash "$homepage_script" "$stage")
copy() {
    [[ -f $1 && ! -L $1 ]] || fail "expected a regular file: $1"
    install -Dm644 -- "$1" "$2"
}
repo=$stage/apt/$channel
bootstrap=$repo/fort-hamilton-$channel.sources
copy "$sources" "$bootstrap"
hash=$(sha256sum < "$bootstrap")
[[ ${hash%% *} == "$pin" ]] || fail 'sources digest mismatch'

metadata=$repo/dists/trixie
for file in Release InRelease Release.gpg main/binary-amd64/Packages{,.gz}; do
    copy "$dist/$file" "$metadata/$file"
done
package=$repo/pool/main/f/fort-hamilton/$asset
copy "$deb" "$package"
bash scripts/verify-apt-promotion.sh "$metadata" "${@:2:5}" "$package"
mv -T -- "$stage" "$out"
