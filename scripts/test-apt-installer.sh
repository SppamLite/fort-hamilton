#!/usr/bin/env bash
set -euo pipefail

image=${1:?missing Debian image}
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bash scripts/stage-homepage.sh "$work/site" --with-cloudsmith

# Only the staged public files enter the disposable client. No host APT access.
"${CONTAINER_ENGINE:-podman}" run --rm -i --network=none -v "$work/site:/site:ro,Z" "$image" bash -euo pipefail <<'CLIENT'
export LC_ALL=C
sh -n /site/install.sh
sources=/etc/apt/sources.list.d
target=$sources/fort-hamilton.sources
legacy=$sources/fort-hamilton-testing.sources
rm "$sources/debian.sources"

# Exercise real apt-helper, APT, dpkg and /bin/sh against an offline fixture.
# Only the local fixture uses Trusted: yes. This test does not exercise Cloudsmith signing.
repo=/repo
index=$repo/dists/trixie/main/binary-amd64
mkdir -p "$index" /pkg/DEBIAN /pkg/usr/bin /etc/ssl/certs
printf 'fixture\n' > /etc/ssl/certs/ca-certificates.crt
cat > /fixture.sources <<'SOURCE'
Types: deb
URIs: file:/repo
Suites: trixie
Components: main
Architectures: amd64
Trusted: yes
SOURCE
hash=$(sha256sum < /fixture.sources)
sed -e 's|^repo=.*|repo=file:/repo|' -e 's|^url=.*|url=file:/fixture.sources|' \
    -e "s/^pin=.*/pin=SHA256:${hash%% *}/" /site/install.sh > /installer

package() {
    local version=$1 deb=fort-hamilton_$1_amd64.deb digest
    cat > /pkg/DEBIAN/control <<CONTROL
Package: fort-hamilton
Version: $version
Architecture: amd64
Maintainer: Test <test@example.invalid>
Description: Installer fixture
CONTROL
    printf '#!/bin/sh\necho "fort (v%s)"\n' "$version" > /pkg/usr/bin/fort
    chmod 755 /pkg/usr/bin/fort
    dpkg-deb --build /pkg "$repo/$deb" >/dev/null
    digest=$(sha256sum < "$repo/$deb")
    {
        cat /pkg/DEBIAN/control
        printf 'Filename: %s\nSize: %s\nSHA256: %s\n\n' "$deb" "$(stat -c %s "$repo/$deb")" "${digest%% *}"
    } > "$index/Packages"
    rm -f /var/lib/apt/lists/*Packages*
}

run() {
    # Provide a controlling terminal for APT while the shell reads a pipeline.
    script -qec "cat ${1:-/installer} | sh" /dev/null </dev/null > /log 2>&1
}
reject() {
    if run "${2:-/installer}" || ! grep -Fq "$1" /log; then
        cat /log >&2
        echo "Expected rejection: $1" >&2
        exit 1
    fi
}
accept() {
    run || { cat /log >&2; apt-cache madison fort-hamilton; exit 1; }
    grep -Fq "Fort $1 is ready" /log
    test "$(dpkg-query -W -f='${Version}' fort-hamilton)" = "$1"
}

reject 'normal user' /site/install.sh
# The slim image has no sudo. Record privileged calls and execute in the container.
printf '#!/bin/sh\necho 1000\n' > /usr/local/bin/id
cat > /usr/local/bin/sudo <<'SUDO'
#!/bin/sh
echo "$*" >> /calls
exec "$@"
SUDO
chmod +x /usr/local/bin/{id,sudo}
if setsid sh /installer </dev/null > /log 2>&1; then exit 1; fi
grep -Fq 'interactive terminal' /log
sed '$d' /installer > /truncated
reject 'Syntax error' /truncated
printf '#!/bin/sh\necho arm64\n' > /usr/local/bin/dpkg
chmod +x /usr/local/bin/dpkg
reject 'Only amd64'
rm /usr/local/bin/dpkg
printf '#!/bin/sh\necho installed\n' > /usr/local/bin/dpkg-query
chmod +x /usr/local/bin/dpkg-query
reject 'fort-validator'
rm /usr/local/bin/dpkg-query
echo 'locally edited' > "$target"
reject 'Unexpected contents'
grep -Fxq 'locally edited' "$target"
rm "$target"
echo 'deb https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian trixie main' > "$sources/manual.list"
reject 'separate Fort entry'
rm "$sources/manual.list"
cp /fixture.sources /original
echo 'changed' >> /fixture.sources
reject 'checksum verification failed'
test ! -e "$target"
test ! -e /calls
mv /original /fixture.sources

package '0.4.0~rc.4'
reject 'No stable Fort candidate'
test ! -e /usr/bin/fort
cmp /fixture.sources "$target"
package 0.4.0
sed 's|^repo=.*|repo=file:/elsewhere|' /installer > /wrong-origin
reject 'single Cloudsmith origin' /wrong-origin
test ! -e /usr/bin/fort
accept 0.4.0
# A cached stable candidate must not be used after a failed refresh.
mv "$index/Packages" /saved-index
reject 'APT refresh failed'
test "$(grep -c '^apt-get install ' /calls)" = 1
mv /saved-index "$index/Packages"
accept 0.4.0
grep -Fxq 'apt-get install --no-remove fort-hamilton=0.4.0' /calls
cp "$target" "$legacy"
reject 'Multiple Fort sources'
rm "$target"
package 0.4.1
accept 0.4.1
test ! -e "$target"
test "$(grep -c '^cp ' /calls)" = 1
echo 'Debian installer checks passed.'
CLIENT
