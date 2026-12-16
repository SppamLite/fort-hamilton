#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
http_image=${2:?missing HTTP server image}
site=$(realpath -e -- "${3:?missing staged site}")
channel=${4:?missing channel}
tag=${5:?missing release tag}
pin=${6:?missing trusted sources digest}
digest=${7:?missing verified package digest}

# The client joins only the server's loopback network, not its filesystem.
work=$(mktemp -d)
cleanup() {
    if [[ -s $work/server.cid ]]; then
        podman --remote=false rm --force --time 0 --ignore --cidfile "$work/server.cid" >/dev/null
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
podman --remote=false run --detach --rm --pull=missing --cidfile "$work/server.cid" \
    --network=none --http-proxy=false --timeout=120 --read-only --user 65534:65534 --cap-drop=all \
    -v "$site:/www:ro,Z" "$http_image" httpd -f -h /www -p 127.0.0.1:8080 >/dev/null

# Check the project root and its assets against the source files, not the staged tree.
homepage=$(sha256sum < docs/index.html)
style=$(sha256sum < docs/fort.css)
editor=$(sha256sum < docs/fort-editor.png)
podman --remote=false run --rm -i --pull=never --http-proxy=false --network="container:$(cat "$work/server.cid")" \
    "$image" bash -euo pipefail -s -- "$channel" "$tag" "$pin" \
    "${homepage%% *}" "${style%% *}" "${editor%% *}" "$digest" <<'CLIENT'
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
channel=$1
tag=$2
pin=$3
version=${tag#v}
name=fort-hamilton-$channel.sources
base=http://127.0.0.1:8080/fort-hamilton
url=$base/apt/$channel/$name
rm /etc/apt/sources.list.d/debian.sources

get=(/usr/lib/apt/apt-helper -o Acquire::Retries=0 download-file)
"${get[@]}" "$base/" /tmp/index.html "SHA256:$4"
"${get[@]}" "$base/fort.css" /tmp/fort.css "SHA256:$5"
"${get[@]}" "$base/fort-editor.png" /tmp/fort-editor.png "SHA256:$6"
echo 'Pages: homepage, stylesheet and editor screenshot match the source files.'

# Exercise the bootstrap trust check before giving APT any source from the server.
fetch=("${get[@]}" "$url")
if "${fetch[@]}" /tmp/wrong "SHA256:$(printf '%064d' 0)" >/tmp/wrong.log 2>&1 ||
    ! grep -Fq 'Hash Sum mismatch' /tmp/wrong.log; then
    cat /tmp/wrong.log >&2
    echo 'Expected rejection of an untrusted .sources file.' >&2
    exit 1
fi
"${fetch[@]}" "/tmp/$name" "SHA256:$pin"
install -m644 "/tmp/$name" "/etc/apt/sources.list.d/$name"
apt-get -qq -o APT::Update::Error-Mode=any update
# Save the expected binary before the slim image clears the APT cache on install.
apt-get -qy --download-only install fort-hamilton >/dev/null
deb=(/var/cache/apt/archives/fort-hamilton_*_amd64.deb)
(( ${#deb[@]} == 1 ))
hash=$(sha256sum < "${deb[0]}")
echo "HTTP cache SHA256: ${hash%% *}"
[[ ${hash%% *} == "$7" ]] || { echo "HTTP cache: expected SHA256 $7" >&2; exit 1; }
dpkg-deb --fsys-tarfile "${deb[0]}" | tar -xOf - ./usr/bin/fort > /tmp/expected-fort
apt-get -qy install fort-hamilton >/dev/null
echo 'HTTP client: extracted and installed SHA256:'
expected=$(sha256sum < /tmp/expected-fort)
installed=$(sha256sum < /usr/bin/fort)
printf '%s\n' "${expected%% *}" "${installed%% *}"
cmp /tmp/expected-fort /usr/bin/fort
[[ $expected == "$installed" ]] || { echo 'HTTP binary hashes differ.' >&2; exit 1; }
test "$(dpkg-query -W -f='${Version}' fort-hamilton)" = "${version/-/\~}"
runuser -u nobody -- /usr/bin/fort --version | grep -Fx "fort ($tag)"
runuser -u nobody -- /usr/bin/fort --help >/dev/null
echo "APT Pages: verified $name and installed $tag from $channel over isolated HTTP."
CLIENT
