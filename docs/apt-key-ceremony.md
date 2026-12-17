# Fort Hamilton APT key ceremony and recovery

Self-hosted fallback only. [Cloudsmith](apt-distribution.md) manages its own repository keys. Run the disposable rehearsal only. Do not create a permanent key or publish any output.

Assume that the workstation, GitHub, Pages, and the Fort repository are all unavailable. Recovery must work from a clean offline computer, physical records, and removable media. Print this procedure before the rehearsal. Do not make access to any required secret, instruction, or tool depend on Fort, an age private key, or a network login.

## Run the disposable software rehearsal

On Linux, use Bash, GnuPG 2.4 (including `gpg-agent`, `gpgconf`, and `gpg-connect-agent`), GNU coreutils, `awk`, `grep`, `sed`, and `cmp`. From the project root, run:

```sh
make apt-check-keys
```

Alternatively, copy [the standalone test](../scripts/check-apt-keys.sh) into an empty directory and run `bash check-apt-keys.sh` there. It needs no network, Fort installation, package, or personal keyring. It takes no arguments. It generates one-day test keys and random passphrases in isolation. Never adapt its unattended passphrase handling for permanent keys.

Expect four results: cold restore, signing and tamper rejection, subkey replacement, and emergency primary revocation. The test deletes the original GnuPG directory before restoring the encrypted backup. It compares the public export and both fingerprints with values from before the simulated loss. It removes its temporary files on exit.

This test uses separate directories on one machine. It cannot test physical media, independent custody, or manual passphrase entry. Complete the offline procedure below with disposable keys before approving a permanent ceremony.

## Decisions before permanent key generation

| Decision | Proposal |
|---|---|
| Public user ID | `Fort Hamilton APT Repository` without a personal email address. Use it only for APT metadata, not Git, release archives, or application secrets. |
| Offline primary | Ed25519, certification only (`[C]`), five years. It authorizes and revokes subkeys. Keep its secret material on the offline side. |
| Workstation subkey | Ed25519, signing only (`[S]`), one year. Use a dedicated OS account and GnuPG directory on encrypted storage. Never give the key to CI. |
| Custody | The sole maintainer operates, verifies, and recovers the keys. Record two separate backup locations and the separate custody of unlock records and revocation material privately. |
| Independent trust | For the first client use a dated paper record of the final HTTPS `.sources` digest. Establish an authenticated way to deliver updates and incident notices to other users before wider adoption. Another URL under the same GitHub account does not qualify. |

The verifier below is a separate public-only environment, not a second person. Compare against the original paper inventory in a separate session. This checks the handoff but provides neither independent human review nor succession. Record that limitation and any recovery contact privately. Do not make recovery depend on Bitwarden or any other password manager.

Use the encrypted workstation for the signing subkey only. Disk encryption protects a powered-off machine, not an unlocked session. A hardware token is optional future hardening, not a prerequisite or a backup.

Record the decisions and a successful offline rehearsal before approving a permanent ceremony. For that ceremony, replace the test identity and lifetimes with the approved values. Repeat the restore and signing tests before the first promotion. Never rehearse a revocation or create a test subkey on the permanent identity.

## Prepare the recovery kit

1. Prepare trusted Linux boot media with Bash, GnuPG 2.4, `gpg-agent`, `gpg-connect-agent`, `gpgconf`, Pinentry, GNU coreutils, `sed`, and `cmp`.
2. Boot without networking or persistent swap. Make sure that the clock and UTC date are correct.
3. Use fresh private working directories on volatile or encrypted storage outside any checkout, sync service, or automatic backup.
4. Prepare separate media for backups, revocation material, and one-way delivery to the workstation. Never reconnect workstation media to the offline computer.
5. Prepare distinct high-entropy passphrases for the offline key, backup encryption, revocation encryption, and workstation copy. Enter them only in Pinentry.
6. Seal each recovery passphrase separately from the media it unlocks. Test access without the normal workstation or password manager.

Keep an independent paper inventory. Record the generation number, UTC date, tool versions, user ID, both full fingerprints, capabilities, expiration dates, file names, and SHA-256 digests. Keep custody details private. Do not include passphrases in the inventory. Keep the latest inventory available even after the loss of one site.

## Start each role in isolation

Use a fresh Bash session and an empty private working directory for each role below. Run this block before receiving files. Keep the same directory throughout that session. Stop on any unexpected result, including a failed command, extra key, or mismatch.

```bash
umask 077
set -o pipefail
home=$PWD/keys
mkdir -m 700 -- "$home" || exit 1
export GNUPGHOME="$home"
GPG_TTY=$(tty)
export GPG_TTY
g() { gpg --no-options --homedir "${home:?}" "$@"; }
```

At each handoff, compare `sha256sum` output with the independent record before using the files. Read `primary` and `sub` from that record with `read -r primary` and `read -r sub`, one full fingerprint per line. Do not use short IDs, email addresses, or values supplied by the file under review.

At the end of each session, run `gpgconf --homedir "$home" --kill all`. Retire temporary storage after the required copies pass their tests. File deletion alone does not reliably erase flash storage.

## 1. Create the disposable identity offline

Use the offline computer. These keys expire in one day. At the first prompt, enter the offline key passphrase. Record the full primary fingerprint from the listing, then enter it at `read`.

```bash
g --quick-generate-key 'Fort Hamilton APT Rehearsal <test@example.invalid>' ed25519 cert 1d
g --fingerprint --list-secret-keys
read -r primary
g --quick-add-key "${primary:?}" ed25519 sign 1d
g --with-subkey-fingerprint --list-secret-keys
```

Expect one `sec` with `[C]` and one `ssb` with `[S]`. Record the subkey fingerprint separately. A fingerprint identifies a key, not the organization that owns it.

```bash
g --armor --export-options export-minimal --output public.asc --export "${primary:?}"
sha256sum public.asc
```

Transfer only `public.asc` to a separate clean, trusted verification environment. Start a fresh public-only role and run:

```bash
g --with-subkey-fingerprint --show-keys public.asc
sha256sum public.asc
```

Compare both full fingerprints, user ID, capabilities, dates, and digest with the original paper inventory. Retain this verified public copy for the signing test. Do not derive the expected values from a restored backup.

## 2. Seal the backups offline

In the original offline session, export the primary and all secret subkeys. Keep `full.pgp` in private scratch storage only. Use the backup passphrase for the first encryption and the revocation passphrase for the second.

```bash
g --output full.pgp --export-secret-keys "${primary:?}"
g --no-symkey-cache --cipher-algo AES256 --output backup.gpg --symmetric full.pgp
g --no-symkey-cache --cipher-algo AES256 --output revoke.gpg \
  --symmetric "$home/openpgp-revocs.d/$primary.rev"
sha256sum backup.gpg revoke.gpg
```

GnuPG creates the primary revocation certificate during key generation. Anyone with the decrypted certificate can invalidate the identity without the primary passphrase. A secret key export does not include this file.

1. Record the digests independently. Copy `backup.gpg` and `public.asc` to each backup site.
2. Store redundant copies of `revoke.gpg` separately from the key backups. Keep the original certificate offline.
3. Compare each copy with the inventory. Label all rehearsal media as disposable.
4. Shut down the original session. Set aside the original home and scratch files. Do not use them in the restore.

## 3. Restore from one backup

Start a clean offline role with only the kit, inventory, unlock records, `public.asc`, and one `backup.gpg`. Match the latest generation and digests first. An old backup can omit a revocation. If exposure is possible, follow the incident procedure instead of returning the old signer to service.

```bash
g --no-symkey-cache --output recovered.pgp --decrypt backup.gpg
```

If decryption fails, stop. Never import partial output. After successful decryption, run:

```bash
g --import recovered.pgp
g --with-subkey-fingerprint --list-secret-keys
g --armor --export-options export-minimal --output restored.asc --export "${primary:?}"
cmp public.asc restored.asc
```

Expect the recorded `sec [C]` and `ssb [S]` without `#`, the same fingerprints and dates, and identical public bytes. Investigate any difference before proceeding. Keep the restored primary offline. Repeat the restore independently from the other backup.

## 4. Provision only the signing subkey

On the restored offline computer, use a second temporary GnuPG directory. The first subkey export can still use the offline passphrase. Never transfer that export. The `!` selects the exact subkey.

```bash
stage=$PWD/stage
mkdir -m 700 -- "$stage" || exit 1
staged() { gpg --no-options --homedir "${stage:?}" "$@"; }
g --export-secret-subkeys "${sub:?}"'!' | staged --import
staged --with-keygrip --with-subkey-fingerprint --list-secret-keys
```

Expect `sec#` (no usable primary secret) and exactly one usable `ssb [S]`. A keygrip is the local agent identifier. Read the keygrip under the signing subkey, not the primary fingerprint or keygrip. Change only this staged copy to the workstation passphrase.

```bash
read -r grip
gpg-connect-agent --homedir "$stage" "PASSWD ${grip:?}" /bye
```

Require a final `OK` and no `ERR`. Clear the staged agent cache. Export again with only the new workstation passphrase. If that fails, stop before transfer.

```bash
gpgconf --homedir "$stage" --kill all
staged --output signer.pgp --export-secret-subkeys "${sub:?}"'!'
gpgconf --homedir "$stage" --kill all
sha256sum signer.pgp
```

Record the transfer digest privately. Send only `signer.pgp` and `public.asc` on dedicated encrypted media. Never enter the offline passphrase on the workstation. A separate GnuPG directory prevents accidental key selection, not compromise of the workstation account.

## 5. Prove signing and verification

Start the workstation role. After comparing both file digests, import the files. Make sure that the listing shows `sec#` and only the intended usable `ssb [S]`. If a usable primary appears, stop and treat the primary as exposed.

```bash
g --import public.asc
g --import signer.pgp
g --with-subkey-fingerprint --list-secret-keys
gpgconf --homedir "$home" --kill all
```

Sign a harmless local challenge with the workstation passphrase. Do not use repository metadata from a release.

```bash
printf 'Label: rehearsal only\n' > Release
g --local-user "${sub:?}"'!' --output InRelease --clearsign Release
g --local-user "${sub:?}"'!' --armor --output Release.gpg --detach-sign Release
```

Give the verifier only `Release`, `InRelease`, and `Release.gpg`. Use the independently retained `public.asc` in the public-only role from step 1.

```bash
g --import public.asc
g --status-fd 1 --output verified --decrypt InRelease
cmp Release verified
g --status-fd 1 --verify Release.gpg Release
```

Require success, identical content, and exactly one `VALIDSIG` per signature. Its first fingerprint must equal `sub` and its last must equal `primary`. Reject expired or revoked keys and signatures. A `Good signature` message alone does not establish identity.

For a negative test, run `printf 'changed\n' > changed` and `g --verify Release.gpg changed`. Require a bad signature and a nonzero exit status.

## 6. Rehearse both revocations with disposable keys only

Never perform these tests on a permanent identity. Never upload the outputs.

1. In the restored offline role, run `g --edit-key "$primary"`. Use `key 1` only after matching the sole disposable subkey fingerprint.
2. Make sure that only that subkey has a selection mark. Use `revkey`, confirm subkey revocation, choose the reason, and `save`.
3. Run `g --quick-add-key "$primary" ed25519 sign 1d`. This proves that the restored primary can authorize a replacement.
4. Export a new public copy as in step 1 under a different filename. Inspect it in another fresh public-only role.
5. Require a revoked old subkey, a new signing fingerprint, and the same unrevoked primary. Reject the old signer even if the signature math still passes.

For total key loss, start another clean offline role with the original disposable `public.asc` and `revoke.gpg` only. Match both digests and the disposable primary fingerprint. Decrypt the certificate with its separate passphrase.

```bash
g --import public.asc
g --no-symkey-cache --output recovered.rev --decrypt revoke.gpg
```

After successful decryption, remove GnuPG's protective colon only in the import stream. This operation revokes the primary in this keyring.

```bash
sed 's/^:-----BEGIN/-----BEGIN/' recovered.rev | g --import
g --with-colons --list-keys "${primary:?}"
```

Require `pub:r:` for the expected primary. Record the date, operators, media tested, results, and unresolved failures without secrets. Shut down all test roles and retire all disposable material. A same-host simulation does not prove independent custody or offline recovery.

## Recovery and publication rules

- Known loss without exposure: restore the latest verified backup offline. Repeat steps 3 through 5 on a clean replacement workstation. Never restore a retired or revoked signer to service.
- Suspected workstation exposure: stop promotion. Revoke the affected subkey offline by fingerprint selection in `--edit-key`. Certify a new subkey and provision it on a rebuilt workstation. Distribute the updated public key and `.sources` through the independent channel. Do not rely on the suspect signer for that update.
- Lost or compromised primary: stop promotion. Apply the sealed revocation certificate to a verified public copy offline. Export and distribute the revoked public key. If revocation is impossible, warn users independently to remove the old trust root. Establish a new primary through a new ceremony and independent verification.
- Planned rotation: start at least 90 days before key expiry. Distribute both subkeys before switching signers. Test fresh and existing clients. For every key change, refresh the inventory and backups and repeat the restore test. Retain the last verified backup until its replacement passes.

Before publication, authenticate the entire channel `.sources` file by an independent SHA-256 digest. Record its URL, suite, architecture, and embedded key. Clients with stale embedded keys need a manually authenticated replacement. Changing Pages alone does not update them.

For [promotion and Pages](apt-distribution.md#from-a-release-to-apt), pin the approved public key and allowed signing fingerprint outside the candidate changes. Require both signatures over the reviewed `Release`, matching package hashes, and fresh metadata. Keep the 90-day metadata lifetime and day-60 renewal separate from key rotation. Neither GitHub nor a restored key proves that a package came from the approved build.
