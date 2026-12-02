#!/bin/sh
set -eu

if [ "$(cat /run/secrets/app-token)" = 'fort-private-sample-file' ] &&
    [ "${FORT_SMOKE_TOKEN-}" = 'fort-private-sample-env' ]; then
    printf 'PASS: file and environment secrets reached the container\n'
else
    printf 'FAIL: one or both dummy secrets were wrong or missing\n' >&2
    exit 1
fi
