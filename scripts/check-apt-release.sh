#!/usr/bin/env bash
# Preserve the original verification-only interface for existing release commands.
set -euo pipefail
if [[ ${1:-} != --verify-only ]] || (( $# > 2 )); then
    echo 'Usage: check-apt-release.sh --verify-only [CLOUDSMITH_DEB]' >&2
    exit 2
fi
shift
export GOWORK=off
exec "${GO:-go}" run -mod=readonly ./cmd/dev verify-apt "$@"
