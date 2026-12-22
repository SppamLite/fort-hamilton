#!/bin/sh
# Parse the entire installer before doing anything, even when piped into sh.
(
set -eu
export LC_ALL=C

fail() {
    printf 'Fort: %s\n' "$1" >&2
    exit 1
}

repo=https://dl.cloudsmith.io/public/sppamlitte/fort-hamilton/deb/debian
url=https://sppamlite.github.io/fort-hamilton/fort-hamilton.sources
pin=SHA256:12cd86bde43094a1ebd8f684c46c14c2210d45a12640dd022f2b9fccffeb41be
sources=/etc/apt/sources.list.d
target=$sources/fort-hamilton.sources

[ -r /etc/os-release ] || fail 'Debian 13 (trixie) is required.'
. /etc/os-release
[ "${ID:-}:${VERSION_ID:-}:${VERSION_CODENAME:-}" = debian:13:trixie ] || fail 'Debian 13 (trixie) is required.'
[ "$(dpkg --print-architecture)" = amd64 ] || fail 'Only amd64 is supported.'
[ "$(id -u)" != 0 ] || fail 'Run as your normal user, not as root or with sudo sh.'
( : </dev/tty ) 2>/dev/null || fail 'Run the installer in an interactive terminal.'
command -v sudo >/dev/null || fail 'Install sudo first.'
[ -s /etc/ssl/certs/ca-certificates.crt ] || fail 'Install ca-certificates first.'
if [ "$(dpkg-query -W -f='${db:Status-Status}' fort-validator 2>/dev/null || :)" = installed ]; then
    fail 'fort-validator also installs /usr/bin/fort. Use the portable Fort archive instead.'
fi

# Only reuse byte-identical configurations, including the original RC source.
# Leave manual setups and locally edited files to their administrator.
configured=
for file in /etc/apt/sources.list "$sources"/*.list "$sources"/*.sources; do
    if [ ! -e "$file" ] && [ ! -L "$file" ]; then continue; fi
    [ -f "$file" ] && [ -r "$file" ] || fail "Cannot inspect $file. Use the manual guide."
    case "$file" in
        "$target"|"$sources/fort-hamilton-testing.sources")
            hash=$(sha256sum < "$file")
            [ "${hash%% *}" = "${pin#SHA256:}" ] || fail "Unexpected contents in $file. Review it before continuing."
            [ -z "$configured" ] || fail 'Multiple Fort sources found. Keep only one.'
            configured=$file
            ;;
        *)
            if grep -Fiq 'sppamlitte/fort-hamilton' "$file"; then
                fail "Found a separate Fort entry in $file. Follow the manual guide without adding another source."
            else
                [ "$?" = 1 ] || fail "Cannot inspect $file. Use the manual guide."
            fi
            ;;
    esac
done

if [ -z "$configured" ]; then
    work=$(mktemp -d)
    trap 'rm -rf -- "$work"' EXIT
    printf '%s\n' 'Verifying the Fort repository configuration…'
    /usr/lib/apt/apt-helper download-file "$url" "$work/fort-hamilton.sources" "$pin" ||
        fail 'Repository download or checksum verification failed. Check the Debian guide.'
    chmod 644 "$work/fort-hamilton.sources"
    sudo cp -T --update=none-fail "$work/fort-hamilton.sources" "$target"
else
    printf 'Using %s\n' "$configured"
fi

sudo apt-get update --error-on=any || fail 'APT refresh failed. Fix the reported error and try again.'
policy=$(apt-cache policy fort-hamilton)
candidate=$(printf '%s\n' "$policy" | awk '$1 == "Candidate:" {print $2}')
printf '%s\n' "$candidate" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' ||
    fail 'No stable Fort candidate. Check apt policy fort-hamilton or use a verified direct download.'

# An exact version alone cannot distinguish two repositories offering it.
versions=$(apt-cache madison fort-hamilton)
origin=$(printf '%s\n' "$versions" | awk -v v="$candidate" '$3 == v && $2 == "|" {print $5, $6, $7, $8}')
[ "$origin" = "$repo trixie/main amd64 Packages" ] ||
    fail 'Expected a single Cloudsmith origin for this version. Check apt policy fort-hamilton.'

# Keep APT prompts on the terminal, not on the pipe containing this script.
sudo apt-get install --no-remove "fort-hamilton=$candidate" </dev/tty
[ "$(/usr/bin/fort --version)" = "fort (v$candidate)" ] || fail 'Installed Fort version does not match the package.'
# Do not run a different executable from the user's PATH.
resolved=$(command -v fort || :)
[ -n "$resolved" ] && [ "$resolved" -ef /usr/bin/fort ] ||
    fail 'Fort is installed at /usr/bin/fort, but PATH does not select it. Run /usr/bin/fort or correct PATH.'
printf 'Fort %s is ready. Run fort to get started.\n' "$candidate"
)
