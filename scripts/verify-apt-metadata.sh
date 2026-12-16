#!/usr/bin/env bash
# Structural and hash checks only. Publication must use verify-apt-promotion.sh.
set -euo pipefail
export LC_ALL=C

if (( $# != 4 && $# != 5 )); then
    echo 'Usage: verify-apt-metadata.sh DIST TAG COMMIT CHANNEL [DEB]' >&2
    exit 2
fi
dist=${1:?missing trixie metadata directory}
tag=${2:?missing expected tag}
commit=${3:?missing expected commit}
channel=${4:?missing expected channel}
release=$dist/Release
index=main/binary-amd64/Packages
packages=$dist/$index
fail() { echo "APT promotion: $*" >&2; exit 1; }


[[ $commit =~ ^[0-9a-f]{40}$ ]] || fail 'invalid commit'
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || fail 'invalid release tag'
[[ $channel == testing || ( $channel == stable && $tag != *-rc.* ) ]] || fail 'invalid channel for this release'


# Expect one release and one package. Reject duplicate fields, including case variants.
field() {
    awk -v key="$2:" 'index(tolower($0), tolower(key)) == 1 {
            if (index($0, key " ") != 1) exit 1
            print substr($0, length(key)+2); n++
        }
        END { if (n != 1) exit 1 }' "$1" || fail "expected one $2 field in $1"
}
expect() {
    local value
    value=$(field "$1" "$2")
    [[ $value == "$3" ]] || fail "unexpected $2 in $1"
}
expect "$release" X-Fort-Tag "$tag"
expect "$release" X-Fort-Commit "$commit"
expect "$release" X-Fort-Channel "$channel"
expect "$release" Label "Fort-Hamilton-${channel^}"
expect "$release" Suite trixie
expect "$release" Codename trixie
expect "$release" Components main
expect "$release" Architectures amd64
issued=$(field "$release" Date)
expires=$(field "$release" Valid-Until)
start=$(date -ud "$issued" +%s)
end=$(date -ud "$expires" +%s)
now=$(date -u +%s)
(( start <= now && now < end && end - start == 90 * 86400 )) || fail 'invalid or expired metadata window'

# Hash fixed paths only. Never open a path taken from a manifest.
for path in "$index" "$index.gz"; do
    hash=$(sha256sum < "$dist/$path")
    size=$(stat -c %s "$dist/$path")
    awk -v path="$path" -v size="$size" -v hash="${hash%% *}" '
        /^[^[:space:]]/ { sha256=($1 == "SHA256:") }
        sha256 && $3 == path { n++; if ($1 != hash || $2 != size || NF != 3) bad=1 }
        END { exit bad || n != 1 }' "$release" || fail "index mismatch: $path"
done
gzip -dc "$packages.gz" | cmp -s - "$packages" || fail 'compressed index differs'
version=${tag#v}
asset=fort-hamilton_${version/-/.}_amd64.deb
expect "$packages" Package fort-hamilton
expect "$packages" Architecture amd64
expect "$packages" Version "${version/-/\~}"
expect "$packages" Filename "pool/main/f/fort-hamilton/$asset"

digest=$(field "$packages" SHA256)
size=$(field "$packages" Size)
[[ $digest =~ ^[0-9a-f]{64}$ && $size =~ ^[1-9][0-9]*$ ]] || fail 'invalid package digest or size'

# Return the validated asset name for reconstruction, or check the downloaded bytes.
if (( $# == 4 )); then
    printf '%s\n' "$asset"
else
    hash=$(sha256sum < "$5")
    [[ ${hash%% *} == "$digest" ]] || fail "package SHA256 mismatch: expected $digest, got ${hash%% *}"
    actual_size=$(stat -c %s -- "$5")
    [[ $actual_size == "$size" ]] || fail "package size mismatch: expected $size, got $actual_size"
fi
