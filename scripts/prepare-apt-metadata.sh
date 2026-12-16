#!/usr/bin/env bash
# Copy only the unsigned review files. Never sign or carry over rehearsal signatures.
set -euo pipefail
export LC_ALL=C

src=${1:?missing builder trixie directory}
out=${2:?missing review directory}
tag=${3:?missing release tag}
commit=${4:?missing release commit}
channel=${5:?missing channel}
deb=${6:?missing package}
digest=${7:?missing verified package digest}
fail() { echo "APT preparation: $*" >&2; exit 1; }
[[ ! -e $out && ! -L $out ]] || fail "output already exists: $out"
parent=$(dirname -- "$out")
mkdir -p -- "$parent"
work=$(mktemp -d "$parent/.apt-review.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
dist=$work/dists/trixie
index=main/binary-amd64/Packages
mkdir -p "$dist/main/binary-amd64"
cp -- "$src/$index"{,.gz} "$dist/main/binary-amd64/"

# Use a single clock reading so the two dates are exactly 90 days apart.
now=$(date -u +%s)
issued=$(date -Ru -d "@$now")
expires=$(date -Ru -d "@$((now + 90 * 86400))")
sed -e "s/^Date: .*/Date: $issued/" -e "s/^Valid-Until: .*/Valid-Until: $expires/" \
    "$src/Release" > "$dist/Release"
printf 'X-Fort-Tag: %s\nX-Fort-Commit: %s\nX-Fort-Channel: %s\n' "$tag" "$commit" "$channel" >> "$dist/Release"

bash scripts/verify-apt-metadata.sh "$dist" "$tag" "$commit" "$channel" "$deb"
grep -Fxq "SHA256: $digest" "$dist/$index" || fail "expected release SHA256 $digest"
grep -E '^(Date|Valid-Until|X-Fort-Tag|X-Fort-Commit|X-Fort-Channel): ' "$dist/Release"
grep -E '^(Package|Version|Architecture|Filename|Size|SHA256): ' "$dist/$index"
mv -Tn -- "$work" "$out"
[[ ! -d $work ]] || fail "output already exists: $out"
