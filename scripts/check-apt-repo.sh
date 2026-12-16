#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
tag=${2:-}
channel=${4-testing}
http_image=${5:-}
digest=${6:-}
if [[ -n $tag ]]; then
    : "${digest:?missing verified package digest}"
    evidence=${7:?missing public download directory}
    name=${APT_DEB##*/}
fi
export LC_ALL=C
work=$(mktemp -d)
repo=$work/repo
pool=$repo/pool/main/f/fort-hamilton
pages_deb=
cleanup() {
    local status=$?
    if [[ -d $work/keys ]]; then
        gpgconf --homedir "$work/keys" --kill gpg-agent || true
    fi
    # Never retain the work tree, signing home or intentionally damaged fixtures.
    if (( status != 0 )) && [[ -n $tag ]]; then
        if [[ -f $pool/$name && ! -L $pool/$name ]]; then
            cp -- "$pool/$name" "$evidence/pool.deb" || true
        fi
        if [[ -f $pages_deb && ! -L $pages_deb ]]; then
            cp -- "$pages_deb" "$evidence/pages.deb" || true
        fi
    fi
    rm -rf -- "$work"
}
trap cleanup EXIT
bash scripts/build-apt-repo.sh "$image" "$repo" "$channel"

dist=$repo/dists/trixie
if [[ -n $tag ]]; then
    check_package() {
        local stage=$1 file=$2 hash
        stat -c "$stage: device=%d inode=%i links=%h size=%s" -- "$file"
        hash=$(sha256sum < "$file")
        echo "$stage SHA256: ${hash%% *}"
        if [[ ${hash%% *} != "$digest" ]]; then
            echo "$stage: expected release SHA256 $digest" >&2
            exit 1
        fi
    }
    check_package 'Builder pool' "$pool/$name"
    commit=${3:?missing release commit}
    printf 'Disposable promotion: %s / %s (%s)\n' "$channel" "$tag" "$commit"
    handoff=$work/metadata/$channel/dists/trixie
    bash scripts/prepare-apt-metadata.sh "$dist" "$work/metadata/$channel" "$tag" "$commit" "$channel" "$pool/$name" "$digest"
fi

# Only the public repository goes into the clients, never the GnuPG home.
mkdir -m 700 "$work/keys"
gpg=(gpg --no-options --homedir "$work/keys" --batch --quiet --no-tty --disable-dirmngr --pinentry-mode loopback --passphrase '')
create_key() {
    "${gpg[@]}" --status-fd 1 "$@" | awk '$2 == "KEY_CREATED" { print $4; n++ } END { exit n != 1 }'
}
primary=$(create_key --quick-generate-key 'Fort APT test <test@example.invalid>' ed25519 cert 1d)
signer=$(create_key --quick-add-key "$primary" ed25519 sign 1d)
sign() {
    "${gpg[@]}" --local-user "$signer!" --clearsign -o "$1/InRelease" "$1/Release"
    "${gpg[@]}" --local-user "$signer!" --armor --detach-sign -o "$1/Release.gpg" "$1/Release"
}
# Simulate the day-60 renewal without waiting or changing the system clock.
with_dates() {
    local start=$1
    sed -e "s/^Date: .*/Date: $(date -Ru -d "@$start")/" \
        -e "s/^Valid-Until: .*/Valid-Until: $(date -Ru -d "@$((start + 90 * 86400))")/" "$2"
}
verify() {
    local tree=$1
    shift
    bash scripts/verify-apt-promotion.sh "$tree" "$work/trusted.gpg" "$signer" "$tag" "$commit" "$channel" "$@"
}
now=$(date -u +%s)
if [[ -n $tag ]]; then
    "${gpg[@]}" --export "$primary" > "$work/trusted.gpg"
    if verify "$handoff" > "$work/check.log" 2>&1 || ! grep -Fq 'signature verification failed' "$work/check.log"; then
        echo 'Expected rejection of the unsigned review files.' >&2
        exit 1
    fi
    now=$(date -ud "$(sed -n 's/^Date: //p' "$handoff/Release")" +%s)
    with_dates "$((now - 60 * 86400))" "$handoff/Release" > "$dist/Release"
fi
sign "$dist"
# Both the public verifier and APT must reject a genuine but expired signature set.
mkdir "$work/stale"
with_dates "$((now - 91 * 86400))" "$dist/Release" > "$work/stale/Release"
sign "$work/stale"
cp "$work/stale/InRelease" "$repo/expired"
write_sources() {
    printf '%s\n' 'Types: deb' "URIs: $1" 'Suites: trixie' 'Components: main' 'Architectures: amd64' 'Signed-By:'
    "${gpg[@]}" --armor --export-options export-minimal --export | sed -e 's/^$/./' -e 's/^/  /'
}
write_sources file:/repo > "$repo/fort-hamilton.sources"
if [[ -n $http_image ]]; then
    path=fort-hamilton/apt/$channel
    source_name=fort-hamilton-$channel.sources
    write_sources "http://127.0.0.1:8080/$path" > "$work/$source_name"
    if [[ $channel == testing ]]; then
        write_sources "https://sppamlite.github.io/$path/" > "$work/https.sources"
    fi
    # Pin the complete bootstrap file before assembling the public tree.
    source_hash=$(sha256sum < "$work/$source_name")
fi

if [[ -n $tag ]]; then
    echo 'APT promotion: checking the original download against the signed index.'
    verify "$dist" "$APT_DEB" 2>&1
    # The renewed Release must be the exact unsigned candidate prepared above.
    index=main/binary-amd64
    with_dates "$now" "$dist/Release" | cmp - "$handoff/Release"
    sign "$handoff"
    gpgconf --homedir "$work/keys" --kill gpg-agent
    rm -rf -- "$work/keys" "$repo/pool"
    asset=$(verify "$handoff")
    echo 'APT promotion: signed 90-day metadata renewed on day 60 with unchanged indexes.'

    reject_handoff() {
        local reason=$1
        shift
        if verify "$@" > "$work/check.log" 2>&1 || ! grep -Fq "$reason" "$work/check.log"; then
            cat "$work/check.log" >&2
            echo "Expected rejection: $reason" >&2
            exit 1
        fi
    }
    reject_handoff 'invalid or expired metadata window' "$work/stale"
    signer=$primary reject_handoff 'signature verification failed' "$handoff"
    if [[ $tag == *-rc.* ]]; then
        channel=stable reject_handoff 'invalid channel' "$handoff"
    else
        other=testing
        if [[ $channel == testing ]]; then other=stable; fi
        channel=$other reject_handoff 'unexpected X-Fort-Channel' "$handoff"
    fi
    if [[ -n $http_image && $channel == testing ]]; then
        bash scripts/check-apt-deployment.sh "$work" "$dist" "$signer" "$tag" "$commit"
        mkdir -p "$pool"
        cp -- "$work/deployment/apt/testing/pool/main/f/fort-hamilton/$asset" "$pool/$asset"
    else
        gh release download "$tag" --repo SppamLite/fort-hamilton --dir "$pool" --pattern "$asset"
    fi

    # Each signature is genuine, but the old InRelease cannot accompany a renewal.
    cp "$handoff/Release" "$handoff/Release.gpg" "$dist/"
    reject_handoff 'InRelease and Release differ' "$dist"
    rm -rf -- "$dist"
    cp -R "$handoff" "$dist"
    printf X >> "$dist/$index/Packages.gz"
    reject_handoff 'index mismatch' "$dist"
    cp "$handoff/$index/Packages.gz" "$dist/$index/"

    check_package 'Reconstructed pool' "$pool/$asset"
    verify "$dist" "$pool/$asset" 2>&1
    cp "$pool/$asset" "$work/changed.deb"
    [[ ! $work/changed.deb -ef $pool/$asset ]] || { echo 'Test copy aliases the pool package.' >&2; exit 1; }
    printf X | dd of="$work/changed.deb" bs=1 conv=notrunc status=none
    reject_handoff 'package SHA256 mismatch' "$dist" "$work/changed.deb"
    echo 'APT promotion: comparing the original and reconstructed packages after the substitution test.'
    cmp -- "$APT_DEB" "$pool/$asset"
    echo 'APT promotion: wrong signer, channel, mixed signatures, expiry, index and package substitutions rejected.'
    echo "Reassembled $tag for $channel from signed metadata and the published package."

    if [[ -n $http_image ]]; then
        mkdir -m755 "$work/site"
        stage_pages() {
            bash scripts/stage-apt-pages.sh "$2" "$work/$source_name" "$1" \
                "$handoff" "$work/trusted.gpg" "$signer" "$tag" "$commit" "$channel" "$pool/$asset" "${3:-.}"
        }
        if stage_pages "$(printf '%064d' 0)" "$work/site/fort-hamilton" > "$work/check.log" 2>&1 ||
            ! grep -Fq 'sources digest mismatch' "$work/check.log" || [[ -e $work/site/fort-hamilton ]]; then
            cat "$work/check.log" >&2
            echo 'Expected staging to reject an untrusted .sources file without exposing a site.' >&2
            exit 1
        fi
        stage_pages "${source_hash%% *}" "$work/site/fort-hamilton" 2>&1
        # A homepage-only edit must not replace, omit or rewrite any APT file.
        mkdir -p "$work/edit/docs"
        cp docs/{index.html,fort.css,fort-editor.png} "$work/edit/docs/"
        printf '\n<!-- rehearsal -->\n' >> "$work/edit/docs/index.html"
        stage_pages "${source_hash%% *}" "$work/rebuilt" "$work/edit"
        cmp "$work/edit/docs/index.html" "$work/rebuilt/index.html"
        diff -r "$work/site/fort-hamilton/apt" "$work/rebuilt/apt"
        echo 'APT Pages: homepage edit preserved the complete repository.'
        pages_deb=$work/site/$path/pool/main/f/fort-hamilton/$asset
        check_package 'Pages staging' "$pages_deb"
        bash scripts/check-apt-pages.sh "$image" "$http_image" "$work/site" "$channel" "$tag" "${source_hash%% *}" "$digest"
    fi
fi

# Use a fresh APT cache and a private copy of the test files for every case.
for test_case in install detached wrong-key signature expired index package; do
    podman --remote=false run --rm -i --pull=never --network=none -v "$(realpath "$repo"):/input:ro,Z" \
        "$image" bash -euo pipefail -s -- "$test_case" "$digest" <<'CLIENT'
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
        (( ${#deb[@]} == 1 ))
        hash=$(sha256sum < "${deb[0]}")
        echo "Offline copy SHA256: ${hash%% *}"
        [[ -z $2 || ${hash%% *} == "$2" ]] || { echo "Offline copy: expected SHA256 $2" >&2; exit 1; }
        "${update[@]}"
        "${install_fort[@]}" >/dev/null
        test "$(dpkg-query -W -f='${Version}' fort-hamilton)" = "$(dpkg-deb -f "${deb[0]}" Version)"
        dpkg-deb --fsys-tarfile "${deb[0]}" | tar -xOf - ./usr/bin/fort > /tmp/expected-fort
        echo 'Offline client: extracted and installed SHA256:'
        expected=$(sha256sum < /tmp/expected-fort)
        installed=$(sha256sum < /usr/bin/fort)
        printf '%s\n' "${expected%% *}" "${installed%% *}"
        cmp /tmp/expected-fort /usr/bin/fort
        [[ $expected == "$installed" ]] || { echo 'Offline binary hashes differ.' >&2; exit 1; }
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
