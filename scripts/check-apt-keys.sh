#!/usr/bin/env bash
# Disposable simulation only. Never accept existing keys, homes or passphrases.
set -euo pipefail
set +x
umask 077
export LC_ALL=C
if (( $# )); then
    echo 'This rehearsal takes no arguments.' >&2
    exit 2
fi

work=$(mktemp -d)
stop() { gpgconf --homedir "$1" --kill all; }
cleanup() {
    local home
    for home in "$work"/*; do
        if [[ -d $home ]]; then stop "$home" || true; fi
    done
    rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fail() { echo "APT key rehearsal: $*" >&2; exit 1; }
g() {
    local home=$1 rc
    shift
    # Keep expected trust warnings out of successful runs, but preserve failure diagnostics.
    gpg --no-options --homedir "$home" --batch --no-tty --quiet --disable-dirmngr \
        --pinentry-mode loopback --no-symkey-cache "$@" 2>"$home/gpg.log" || {
        rc=$?
        cat "$home/gpg.log" >&2
        return "$rc"
    }
}
phrase() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
offline=$(phrase)
backup=$(phrase)
revoke=$(phrase)
original=$work/original
restored=$work/restored
verifier=$work/verifier
lost=$work/lost
mkdir "$original" "$verifier"

# Pin each fingerprint at creation, before any backup or transfer.
create_key() {
    local home=$1
    shift
    g "$home" --status-fd 1 --passphrase-fd 3 "$@" 3<<<"$offline" |
        awk '$2 == "KEY_CREATED" && $4 ~ /^[A-F0-9]+$/ && length($4) == 40 { print $4; n++ }
             END { exit n != 1 }'
}
public_key() {
    g "$1" --armor --export-options export-minimal --export "$primary"
}
# Field 15 distinguishes a missing primary secret (#) from usable material (+).
check_secrets() {
    local home=$1 marker=$2 sub=$3
    g "$home" --with-colons --list-secret-keys |
        awk -F: -v primary="$primary" -v marker="$marker" -v signing_fpr="$sub" '
            $1 == "sec" || $1 == "ssb" { kind=$1; secret=$15; usage=$12 }
            $1 == "fpr" && kind == "sec" {
                if ($10 != primary || secret != marker || usage !~ /^c[A-Z]*$/) bad=1
                roots++
            }
            $1 == "fpr" && kind == "ssb" && secret != "#" {
                if ($10 != signing_fpr || secret != "+" || usage != "s") bad=1
                signers++
            }
            END { exit bad || roots != 1 || signers != 1 }' || fail 'unexpected secret key inventory'
}

primary=$(create_key "$original" --quick-generate-key 'Fort Hamilton APT Rehearsal <test@example.invalid>' ed25519 cert 1d)
first=$(create_key "$original" --quick-add-key "$primary" ed25519 sign 1d)
check_secrets "$original" + "$first"
public_key "$original" > "$work/public.asc"
g "$verifier" --import "$work/public.asc"
g "$original" --passphrase-fd 3 --output "$original/full.pgp" --export-secret-keys "$primary" 3<<<"$offline"
g "$original" --passphrase-fd 3 --cipher-algo AES256 --output "$work/backup.gpg" \
    --symmetric "$original/full.pgp" 3<<<"$backup"
g "$original" --passphrase-fd 3 --cipher-algo AES256 --output "$work/revoke.gpg" \
    --symmetric "$original/openpgp-revocs.d/$primary.rev" 3<<<"$revoke"
stop "$original"
rm -rf -- "$original"

mkdir "$restored"
if g "$restored" --passphrase-fd 3 --status-fd 1 --output /dev/null --decrypt "$work/backup.gpg" \
    3<<<"$revoke" > "$work/status" 2>/dev/null || ! grep -Fq '[GNUPG:] DECRYPTION_FAILED' "$work/status"; then
    fail 'expected backup decryption to reject the wrong passphrase'
fi
g "$restored" --passphrase-fd 3 --output "$restored/recovered.pgp" --decrypt "$work/backup.gpg" 3<<<"$backup"
g "$restored" --passphrase-fd 3 --import "$restored/recovered.pgp" 3<<<"$offline"
check_secrets "$restored" + "$first"
public_key "$restored" | cmp "$work/public.asc" -
echo 'APT keys: cold restore and original public key match passed'

verify_signature() {
    local sub=$1
    shift
    g "$verifier" --status-fd 1 "$@" |
        awk -v primary="$primary" -v signing_fpr="$sub" '
            $2 == "VALIDSIG" { n++; if ($3 != signing_fpr || $NF != primary) bad=1 }
            $2 ~ /^(REVKEYSIG|EXPKEYSIG|EXPSIG|BADSIG|ERRSIG)$/ { bad=1 }
            END { exit bad || n != 1 }' || fail 'untrusted signature'
}

sign_and_verify() {
    local sub=$1 stage=$work/stage signer=$work/signer pass grip reply
    pass=$(phrase)
    mkdir "$stage" "$signer"
    g "$restored" --passphrase-fd 3 --export-secret-subkeys "$sub!" 3<<<"$offline" |
        g "$stage" --passphrase-fd 3 --import 3<<<"$offline"
    check_secrets "$stage" '#' "$sub"
    grip=$(g "$stage" --with-colons --with-keygrip --list-secret-keys |
        awk -F: -v signing_fpr="$sub" '$1 == "fpr" { selected=($10 == signing_fpr) } selected && $1 == "grp" { print $10 }')
    [[ $grip =~ ^[A-F0-9]{40}$ ]] || fail 'missing signing keygrip'
    # Answer only the staged agent's two passphrase inquiries, never the user's agent.
    reply=$(gpg-connect-agent --homedir "$stage" --no-history <<EOF
OPTION pinentry-mode=loopback
/let old $offline
/let new $pass
/definq PASSPHRASE old
/definq NEW_PASSPHRASE new
PASSWD $grip
/bye
EOF
    )
    [[ $reply == *$'\nOK' && $reply != *ERR* ]] || fail 'cannot change the staged subkey passphrase'
    stop "$stage"
    g "$stage" --passphrase-fd 3 --export-secret-subkeys "$sub!" 3<<<"$pass" |
        g "$signer" --passphrase-fd 3 --import 3<<<"$pass"
    stop "$stage"
    rm -rf -- "$stage"
    check_secrets "$signer" '#' "$sub"
    stop "$signer"
    printf 'Label: rehearsal only\n' > "$work/$sub.Release"
    g "$signer" --passphrase-fd 3 --local-user "$sub!" --output "$work/$sub.InRelease" \
        --clearsign "$work/$sub.Release" 3<<<"$pass"
    g "$signer" --passphrase-fd 3 --local-user "$sub!" --armor --output "$work/$sub.gpg" \
        --detach-sign "$work/$sub.Release" 3<<<"$pass"
    stop "$signer"
    rm -rf -- "$signer"
    verify_signature "$sub" --output "$work/$sub.verified" --decrypt "$work/$sub.InRelease"
    cmp "$work/$sub.Release" "$work/$sub.verified"
    verify_signature "$sub" --verify "$work/$sub.gpg" "$work/$sub.Release"
}

sign_and_verify "$first"
printf 'changed\n' > "$work/changed"
if g "$verifier" --status-fd 1 --verify "$work/$first.gpg" "$work/changed" > "$work/status" 2>/dev/null ||
    ! grep -Fq '[GNUPG:] BADSIG ' "$work/status"; then
    fail 'expected altered metadata to produce a bad signature'
fi
echo 'APT keys: isolated signer, both signature formats and tamper rejection passed'

# The restored key has exactly one subkey. Select it, revoke for compromise and save.
printf '%s\n' 'key 1' revkey y 2 '' y save |
    g "$restored" --passphrase-fd 3 --command-fd 0 --edit-key "$primary" 3<<<"$offline"
replacement=$(create_key "$restored" --quick-add-key "$primary" ed25519 sign 1d)
[[ $replacement != "$first" ]] || fail 'expected a different signing subkey'
public_key "$restored" | g "$verifier" --import
# GnuPG can report a valid mathematical signature even for a revoked key.
g "$verifier" --status-fd 1 --verify "$work/$first.gpg" "$work/$first.Release" > "$work/status" 2>/dev/null || true
grep -Fq '[GNUPG:] REVKEYSIG ' "$work/status" || fail 'old signer was not revoked'
sign_and_verify "$replacement"
echo 'APT keys: revoked signer and working replacement under the original primary passed'

# Simulate total key loss with only the original public key and sealed certificate.
stop "$restored"
rm -rf -- "$restored"
mkdir "$lost"
g "$lost" --import "$work/public.asc"
g "$lost" --passphrase-fd 3 --output "$lost/recovered.rev" --decrypt "$work/revoke.gpg" 3<<<"$revoke"
sed 's/^:-----BEGIN/-----BEGIN/' "$lost/recovered.rev" | g "$lost" --import
g "$lost" --with-colons --list-keys "$primary" | grep -q '^pub:r:' || fail 'primary was not revoked'
echo 'APT keys: emergency primary revocation without private keys passed'
