#!/usr/bin/env bash
set -euo pipefail

tag=${VERSION:-}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo 'Set VERSION to a final release tag (vX.Y.Z). Release candidates stay on GitHub.' >&2
    exit 2
fi
preview=(--dry-run)
if (( $# )); then
    if (( $# != 2 )) || [[ $1 != --confirm || $2 != "$tag" ]]; then
        echo 'CONFIRM must exactly match VERSION to publish.' >&2
        exit 2
    fi
    if [[ -n ${CI:-} || -n ${GITHUB_ACTIONS:-} ]]; then
        echo 'Cloudsmith publication is local only, not available in CI.' >&2
        exit 1
    fi
    preview=()
fi

cli=${CLOUDSMITH:-cloudsmith}
if ! command -v -- "$cli" >/dev/null; then
    echo 'Install the Cloudsmith CLI or set CLOUDSMITH to its executable path.' >&2
    exit 1
fi
destination=sppamlitte/fort-hamilton/debian/trixie
deb=dist/fort-hamilton_${tag#v}_amd64.deb
# Detect a concurrent build replacing dist/ during the network checks.
checksum=$(sha256sum -- "$deb")
bash scripts/check-apt-release.sh --verify-only
"$cli" whoami
sha256sum --strict -c - <<< "$checksum"
printf 'Cloudsmith: %s -> %s (main)\n' "$deb" "$destination"
"$cli" push deb "${preview[@]}" --component main --no-republish "$destination" "$deb"

if (( ${#preview[@]} )); then
    echo "Dry run only. After review: make promote-apt VERSION=$tag CONFIRM=$tag"
else
    echo 'Check the APT candidate and compare the downloaded package with the local build. See docs/releases.md.'
fi
