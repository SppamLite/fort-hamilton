#!/usr/bin/env bash
set -euo pipefail

# Run in the unprivileged build job, before any credentials for signing are available.
cd dist
shopt -s nullglob
archives=(*.tar.gz)
debs=(fort-hamilton_*_amd64.deb)
rpms=(fort-hamilton-*.x86_64.rpm)
if (( ${#archives[@]} != 1 || ${#debs[@]} != 1 || ${#rpms[@]} != 1 )); then
    echo 'Expected exactly one archive, one Debian package and one RPM.' >&2
    exit 1
fi

binary=fort_linux_amd64_v1/fort
if [[ -n ${1:-} ]]; then
    if [[ ${archives[0]} != fort-linux-amd64.tar.gz || $("$binary" --version) != "fort ($1)" ]]; then
        echo "Expected fort-linux-amd64.tar.gz and Fort version $1." >&2
        exit 1
    fi
fi

tar -xOzf "${archives[0]}" fort | cmp - "$binary"
ar p "${debs[0]}" data.tar.gz | tar -xOzf - ./usr/bin/fort | cmp - "$binary"
rpm_file() { rpm2cpio "${rpms[0]}" | cpio --quiet -i --to-stdout "$1"; }
rpm_file ./usr/bin/fort | cmp - "$binary"

notices=licenses/THIRD-PARTY-NOTICES.txt
sources=licenses/MPL-SOURCES.zip
grep -Fq 'github.com/getsops/sops/v3 ' "$notices"
grep -Fq 'Mozilla Public License' "$notices"
for notice in 'Lucent Technologies Inc.' 'Developed at SunSoft' 'Takatoshi Nakagawa' 'Matthew Endsley'; do
    grep -Fq "$notice" "$notices" || { echo "Missing inline notice: $notice" >&2; exit 1; }
done
python3 - "$sources" <<'PY'
import sys
import zipfile

with zipfile.ZipFile(sys.argv[1]) as archive:
    if archive.testzip() is not None:
        sys.exit('Corrupt MPL source archive')
    roots = [n.removesuffix('go.mod') for n in archive.namelist()
             if n.startswith('github.com/getsops/sops/v3@') and n.endswith('/go.mod')]
    if len(roots) != 1:
        sys.exit('Expected exactly one patched SOPS module')
    for path in ('LICENSE', 'audit/audit.go', 'audit/fort_cli_audit_only.go',
                 'cmd/sops/audit.go', 'cmd/sops/main.go', 'keyservice/keyservice.proto'):
        if not archive.read(roots[0] + path):
            sys.exit('Empty SOPS source: ' + path)
    if b'configureAudit()' not in archive.read(roots[0] + 'cmd/sops/main.go'):
        sys.exit('Expected the patched SOPS source')
PY
for file in ../LICENSE "$notices" "$sources"; do
    tar -xOzf "${archives[0]}" "${file##*/}" | cmp - "$file"
done
doc=./usr/share/doc/fort-hamilton
{ cat ../LICENSE; echo; cat "$notices"; } | cmp - licenses/copyright
ar p "${debs[0]}" data.tar.gz | tar -xOzf - "$doc/copyright" | cmp - licenses/copyright
ar p "${debs[0]}" data.tar.gz | tar -xOzf - "$doc/MPL-SOURCES.zip" | cmp - "$sources"
rpm_file ./usr/share/licenses/fort-hamilton/LICENSE | cmp - ../LICENSE
rpm_file ./usr/share/licenses/fort-hamilton/THIRD-PARTY-NOTICES.txt | cmp - "$notices"
rpm_file "$doc/MPL-SOURCES.zip" | cmp - "$sources"
