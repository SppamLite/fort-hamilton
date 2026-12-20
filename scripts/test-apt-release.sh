#!/usr/bin/env bash
# Exercise the upload checks offline without touching a checkout's tags or dist/.
set -euo pipefail
root=$PWD
script=$root/scripts/check-apt-release.sh
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
mkdir dist github tmp
export TMPDIR=$work/tmp GOWORK=off GOPROXY=off
ln -s "$root"/{go.mod,go.sum,cmd,internal} .
unset CHANNEL APT_DEB CLOUDSMITH_DEB CONFIRM MAKEFLAGS GNUMAKEFLAGS MAKEOVERRIDES
export VERSION=v1.2.3 asset=fort-hamilton_1.2.3_amd64.deb
export commit=0123456789abcdef0123456789abcdef01234567

cat > git <<'STUB'
#!/usr/bin/env bash
[[ $* == "rev-parse --quiet --verify refs/tags/$VERSION^{commit}" ]] || exit 1
echo "$commit"
STUB
cat > gh <<'STUB'
#!/usr/bin/env bash
case "$1 $2" in
    "api repos/SppamLite/fort-hamilton/releases/tags/$VERSION")
        printf '{"tag_name":"%s","published_at":"2026-01-01T00:00:00Z","immutable":true,%s"prerelease":%s,"assets":[{"name":"%s"},{"name":"SHA256SUMS"}]}\n' \
            "${remote_tag:-$VERSION}" "$draft_field" "${prerelease:-false}" "$asset"
        ;;
    "api repos/SppamLite/fort-hamilton/commits/refs/tags/$VERSION") printf '{"sha":"%s"}\n' "${remote_commit:-$commit}" ;;
    'release download')
        [[ $* == "release download $VERSION --repo SppamLite/fort-hamilton --dir $7 --pattern $asset --pattern SHA256SUMS" ]] || exit 1
        cp "github/$asset" github/SHA256SUMS "$7/" || exit 1
        if [[ -n ${replace_during_download:-} ]]; then echo changed >> "dist/$asset"; fi
        ;;
    *) exit 1 ;;
esac
STUB
cat > cloudsmith <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> calls
if [[ $1 == whoami && -n ${fail_auth:-} ]]; then exit 1; fi
if [[ $1 == whoami && -n ${replace_deb:-} ]]; then echo changed >> "dist/$asset"; fi
if [[ $1 == whoami && -n ${replace_sums:-} ]]; then echo changed >> dist/SHA256SUMS; fi
if [[ $1 == push && -n ${fail_push:-} ]]; then exit 1; fi
STUB
chmod +x git gh cloudsmith
export PATH="$work:$PATH" CLOUDSMITH="$work/cloudsmith"
export draft_field='"draft":false,'
: > calls
verify() { bash "$script" --verify-only "$@"; }
reject() {
    if verify cloudsmith.deb >log 2>&1 || ! grep -Fq "$1" log; then
        cat log >&2
        echo "Expected rejection: $1" >&2
        exit 1
    fi
}

fixture() {
    printf 'local package\n' > "dist/$asset"
    (cd dist && sha256sum "$asset" > SHA256SUMS)
    cp "dist/$asset" dist/SHA256SUMS github/
    cp "dist/$asset" cloudsmith.deb
}
fixture
if bash "$script" invalid >log 2>&1 || ! grep -Fq 'Usage:' log; then
    echo 'Expected rejection of an invalid verification mode.' >&2
    exit 1
fi
APT_DEB=cloudsmith.deb reject 'Do not set APT_DEB'
verify
verify cloudsmith.deb
CHANNEL=stable verify cloudsmith.deb
VERSION=v1.2.3-rc.1 reject 'Release candidates stay on GitHub'
CHANNEL=testing reject 'Cloudsmith has one stable repository'
CHANNEL=testing VERSION=v1.2.3-rc.1 reject 'Cloudsmith has one stable repository'
draft_field='' reject 'expected an immutable release'
remote_tag=v1.2.4 reject 'expected an immutable release'
prerelease=true reject 'expected an immutable release'
remote_commit=wrong reject 'does not match local commit'
make --no-print-directory -f "$root/Makefile" verify-apt VERSION="$VERSION" CLOUDSMITH_DEB=cloudsmith.deb
if compgen -G 'tmp/fort-apt.*' >/dev/null; then echo 'Successful checks left downloads behind.' >&2; exit 1; fi
echo changed >> cloudsmith.deb
reject 'Cloudsmith package SHA256 mismatch'
grep -Fq 'Cloudsmith SHA256:' tmp/fort-apt.*/integrity.log
fixture
echo changed >> "github/$asset"
reject 'GitHub package SHA256 mismatch'
fixture
echo changed >> github/SHA256SUMS
reject 'GitHub and local SHA256SUMS differ'
fixture
echo changed >> "dist/$asset"
reject 'expected the exact checksum'
fixture
cat github/SHA256SUMS >> dist/SHA256SUMS
reject 'expected the exact checksum'
rm dist/SHA256SUMS
reject 'expected the original'

# Exercise the Make interface in isolation. Never invoke an installed Cloudsmith CLI.
fixture
test ! -s calls
unset CI GITHUB_ACTIONS CONFIRM
promote() {
    : > calls
    make --no-print-directory -f "$root/Makefile" promote-apt VERSION="$VERSION" "$@" >log 2>&1 || {
        cat log >&2
        return 1
    }
}
reject_promotion() {
    local expected=$1
    shift
    if promote "$@" 2>/dev/null || ! grep -Fq "$expected" log || [[ -s calls ]]; then
        cat log calls >&2
        echo "Expected rejection before Cloudsmith: $expected" >&2
        exit 1
    fi
}
args="--component main --no-republish sppamlitte/fort-hamilton/debian/trixie dist/$asset"
promote
printf 'whoami\npush deb --dry-run %s\n' "$args" | diff - calls
CONFIRM=$VERSION promote
printf 'whoami\npush deb --dry-run %s\n' "$args" | diff - calls
promote CONFIRM="$VERSION"
printf 'whoami\npush deb %s\n' "$args" | diff - calls
reject_promotion 'CONFIRM must exactly match' CONFIRM=v1.2.4
reject_promotion 'CONFIRM must exactly match' CONFIRM=
VERSION=v1.2.3-rc.1 reject_promotion 'Release candidates stay on GitHub'
CI=true reject_promotion 'not available in CI' CONFIRM="$VERSION"
GITHUB_ACTIONS=true reject_promotion 'not available in CI' CONFIRM="$VERSION"
draft_field='' reject_promotion 'expected an immutable release' CONFIRM="$VERSION"
replace_during_download=1 reject_promotion 'local package changed' CONFIRM="$VERSION"
fixture
if fail_auth=1 promote CONFIRM="$VERSION" 2>/dev/null; then exit 1; fi
printf 'whoami\n' | diff - calls
if fail_push=1 promote CONFIRM="$VERSION" 2>/dev/null; then exit 1; fi
printf 'whoami\npush deb %s\n' "$args" | diff - calls
if replace_sums=1 promote CONFIRM="$VERSION" 2>/dev/null; then exit 1; fi
printf 'whoami\n' | diff - calls
fixture
if replace_deb=1 promote CONFIRM="$VERSION" 2>/dev/null; then exit 1; fi
printf 'whoami\n' | diff - calls
fixture
echo changed >> "github/$asset"
reject_promotion 'GitHub package SHA256 mismatch' CONFIRM="$VERSION"
echo 'Cloudsmith preview, confirmation and rejection checks passed offline.'
