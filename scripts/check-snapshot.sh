#!/bin/sh
set -eu

binary=$1
version=$2
description=$(LC_ALL=C file -b "$binary")
case "$description" in
    *ELF*x86-64*'statically linked'*) ;;
    *)
        echo "Expected a static Linux amd64 executable, got: $description" >&2
        exit 1
        ;;
esac
"$binary" --help >/dev/null
actual=$("$binary" --version)
if [ "$actual" != "fort ($version)" ]; then
    echo "Expected fort ($version), got: $actual" >&2
    exit 1
fi
