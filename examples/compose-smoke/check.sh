#!/bin/sh
set -eu

mapped=${FORT_SMOKE_MAPPED-}
inherited=${FORT_SMOKE_INHERITED-}
. ./dummy-values.txt

if [ "$mapped" = "$FORT_SMOKE_SOURCE" ] && [ "$inherited" = "$FORT_SMOKE_INHERITED" ]; then
    printf 'PASS: both expected dummy values reached the container\n'
else
    printf 'FAIL: one or both dummy values were wrong or missing\n' >&2
    exit 1
fi
