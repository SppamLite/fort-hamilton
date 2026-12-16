#!/usr/bin/env bash
# Public-only handoff. The caller supplies the trust pins, never the candidate tree.
set -euo pipefail
export LC_ALL=C

if (( $# != 6 && $# != 7 )); then
    echo 'Usage: verify-apt-promotion.sh DIST KEYRING SIGNER TAG COMMIT CHANNEL [DEB]' >&2
    exit 2
fi
dist=${1:?missing trixie metadata directory}
keyring=$(realpath -e -- "${2:?missing trusted public keyring}")
signer=${3:?missing signing subkey fingerprint}
release=$dist/Release
fail() { echo "APT promotion: $*" >&2; exit 1; }

[[ $signer =~ ^[0-9A-F]{40}$ ]] || fail 'invalid signing fingerprint'
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
verify() {
    gpgv --homedir "$work" --keyring "$keyring" --status-fd 1 "$@" 2>"$work/log" |
        awk -v signer="$signer" '
            $2 == "VALIDSIG" { n++; if ($3 != signer) bad=1 }
            $2 ~ /^(EXPKEYSIG|EXPSIG|REVKEYSIG|BADSIG|ERRSIG)$/ { bad=1 }
            END { exit bad || n != 1 }' || { cat "$work/log" >&2; fail 'signature verification failed'; }
}
verify "$dist/Release.gpg" "$release"
verify --output "$work/clear" "$dist/InRelease"
cmp -s "$work/clear" "$release" || fail 'InRelease and Release differ'
bash scripts/verify-apt-metadata.sh "$dist" "${@:4}"
