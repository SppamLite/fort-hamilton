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
rpm2cpio "${rpms[0]}" | cpio --quiet -i --to-stdout ./usr/bin/fort | cmp - "$binary"
