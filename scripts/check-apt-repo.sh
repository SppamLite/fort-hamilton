#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
work=$(mktemp -d)
cleanup() {
    if [[ -d $work/keys ]]; then
        gpgconf --homedir "$work/keys" --kill gpg-agent || true
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
repo=$work/repo
bash scripts/build-apt-repo.sh "$image" "$repo"

# Only the public repository goes into the clients, never the GnuPG home.
mkdir -m 700 "$work/keys"
gpg=(gpg --no-options --homedir "$work/keys" --batch --quiet --pinentry-mode loopback --passphrase '')
"${gpg[@]}" --quick-generate-key 'Fort APT test <test@example.invalid>' ed25519 sign 1d
dist=$repo/dists/trixie
"${gpg[@]}" --clearsign -o "$dist/InRelease" "$dist/Release"
"${gpg[@]}" --armor --detach-sign -o "$dist/Release.gpg" "$dist/Release"
# Sign stale dates so APT has to check freshness, not just the signature.
LC_ALL=C sed -e "s/^Date: .*/Date: $(LC_ALL=C date -Ru -d '2 days ago')/" \
    -e "s/^Valid-Until: .*/Valid-Until: $(LC_ALL=C date -Ru -d yesterday)/" "$dist/Release" |
    "${gpg[@]}" --clearsign -o "$repo/expired"
{
    printf '%s\n' 'Types: deb' 'URIs: file:/repo' 'Suites: trixie' 'Components: main' 'Architectures: amd64' 'Signed-By:'
    "${gpg[@]}" --armor --export-options export-minimal --export | sed -e 's/^$/./' -e 's/^/  /'
} > "$repo/fort-hamilton.sources"

# Use a fresh APT cache and a private copy of the test files for every case.
for test_case in install detached wrong-key signature expired index package; do
    podman --remote=false run --rm -i --pull=never --network=none -v "$(realpath "$repo"):/input:ro,Z" \
        "$image" bash -euo pipefail -s -- "$test_case" <<'CLIENT'
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
cp -R /input /repo
rm /etc/apt/sources.list.d/debian.sources
source_file=/etc/apt/sources.list.d/fort-hamilton.sources
install -m 644 /repo/fort-hamilton.sources "$source_file"
dist=/repo/dists/trixie
deb=(/repo/pool/main/f/fort-hamilton/*.deb)
update=(apt-get -qq -o APT::Update::Error-Mode=any update)
install_fort=(apt-get -qy install fort-hamilton)

reject() {
    local reason=$1 status=0
    shift
    "$@" >/tmp/apt.log 2>&1 || status=$?
    if [[ $status != 100 ]] || ! grep -Eiq "$reason" /tmp/apt.log; then
        cat /tmp/apt.log >&2
        echo "Expected APT to reject: $reason" >&2
        exit 1
    fi
}

case $1 in
    install)
        "${update[@]}"
        "${install_fort[@]}" >/dev/null
        test "$(dpkg-query -W -f='${Version}' fort-hamilton)" = "$(dpkg-deb -f "${deb[0]}" Version)"
        dpkg-deb --fsys-tarfile "${deb[0]}" | tar -xOf - ./usr/bin/fort | cmp - /usr/bin/fort
        runuser -u nobody -- /usr/bin/fort --version
        runuser -u nobody -- /usr/bin/fort --help >/dev/null
        ;;
    detached)
        rm "$dist/InRelease"
        "${update[@]}"
        ;;
    wrong-key)
        sed -i '/^Signed-By:/,$d' "$source_file"
        echo 'Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg' >> "$source_file"
        reject 'Missing key|NO_PUBKEY' "${update[@]}"
        ;;
    signature)
        sed -i 's/^Label: .*/Label: changed/' "$dist/InRelease"
        reject 'message has been manipulated|bad signature|BADSIG' "${update[@]}"
        ;;
    expired)
        mv /repo/expired "$dist/InRelease"
        reject 'Release file .* is expired' "${update[@]}"
        ;;
    index)
        # Change a byte in both representations without changing file sizes.
        for file in "$dist"/main/binary-amd64/Packages{,.gz}; do
            printf X | dd of="$file" bs=1 seek=4 conv=notrunc status=none
        done
        reject 'Hash Sum mismatch' "${update[@]}"
        ;;
    package)
        "${update[@]}"
        printf X | dd of="${deb[0]}" bs=1 conv=notrunc status=none
        reject 'Hash Sum mismatch' "${install_fort[@]}"
        test ! -e /usr/bin/fort
        ;;
esac
echo "APT $1: passed"
CLIENT
done
