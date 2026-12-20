# Fort Hamilton APT key ceremony and recovery

Use this procedure only to rehearse the [inactive self-hosted fallback](apt-distribution.md#self-hosted-fallback-only). [Cloudsmith](apt-distribution.md#cloudsmith-repository) manages the live repository keys. Use disposable keys only. Do not create a permanent key or publish any output.

The [software rehearsal](#run-the-disposable-software-rehearsal) uses one computer. For the [offline rehearsal](#prepare-the-recovery-kit), print this procedure first. Assume that the workstation, GitHub, Pages and the Fort repository are all unavailable. Recovery must work with a clean offline computer, physical records and removable media. Do not rely on Fort, an age private key or a network login for any required secret, instruction or tool.

## Run the disposable software rehearsal

On Linux, use Bash, GnuPG 2.4 (including `gpg-agent`, `gpgconf`, and `gpg-connect-agent`), GNU coreutils, `awk`, `grep`, `sed`, and `cmp`. Never adapt the test's unattended passphrase handling for permanent keys. From the project root, run:

```sh
make apt-check-keys
```

Alternatively, copy [the standalone test](../scripts/check-apt-keys.sh) into an empty directory. Run `bash check-apt-keys.sh` there. It takes no arguments and needs no network, Fort installation, package or personal keyring.

The test generates one-day keys and random passphrases in separate directories on one machine. Expect four results:

1. The test deletes the original GnuPG directory, rejects a wrong passphrase and restores the encrypted backup. The public export and both fingerprints match the records from before the simulated loss.
2. The isolated signer produces both signature formats. The verifier rejects altered content.
3. The original primary authorizes a working replacement for the revoked signing subkey.
4. The sealed certificate revokes the primary without private keys.

The test removes its temporary files on exit. It cannot test physical media, independent custody or manual passphrase entry. Before you approve a permanent ceremony, complete the offline procedure below with disposable keys.

## Decisions before permanent key generation

| Decision | Proposal |
|---|---|
| Public user ID | `Fort Hamilton APT Repository` without a personal email address. Use it only for APT metadata, not Git, release archives, or application secrets. |
| Offline primary | Ed25519, certification only (`[C]`), five years. It authorizes and revokes subkeys. Keep its secret material on the offline side. |
| Workstation subkey | Ed25519, signing only (`[S]`), one year. Use a dedicated OS account and GnuPG directory on encrypted storage. Never give the key to CI. |
| Custody | The sole maintainer operates, tests and recovers the keys. Privately record the two backup locations and how you keep the unlock records and revocation material separate. |
| Independent trust | For the first client, use a dated paper record of the final HTTPS `.sources` digest. Before wider adoption, establish an authenticated way to deliver updates and incident notices to other users. Another URL under the same GitHub account does not qualify. |

The verifier is a separate environment with only public keys, not a second person. In a separate session, compare the transferred files with the original paper inventory. This tests the transfer but provides neither independent human review nor a successor. Record that limitation and any recovery contact privately. Do not make recovery depend on Bitwarden or any other password manager.

Use the encrypted workstation for the signing subkey only. Disk encryption protects a powered-off machine, not an unlocked session. A hardware token is optional future hardening, not a prerequisite or a backup.

Before you approve a permanent ceremony, record these decisions and a successful offline rehearsal. Never rehearse a revocation or create a test subkey on a permanent identity. For a separately approved permanent ceremony, replace the test identity and lifetimes with the approved values. Before the first promotion, repeat the restore and signing tests.

## Prepare the recovery kit

1. Prepare trusted Linux boot media with Bash, GnuPG 2.4, `gpg-agent`, `gpg-connect-agent`, `gpgconf`, Pinentry, GNU coreutils, `sed`, and `cmp`.
2. Boot without networking or persistent swap.
3. Make sure that the clock and UTC date are correct.
4. Use fresh private working directories on volatile or encrypted storage outside any checkout, sync service or automatic backup.
5. Prepare separate media for backups, revocation material and one-way delivery to the workstation. Never reconnect workstation media to the offline computer.
6. Prepare distinct high-entropy passphrases for the offline key, backup encryption, revocation encryption and workstation copy. Enter them only in Pinentry.
7. Seal each recovery passphrase separately from the media it unlocks.
8. Test access without the normal workstation or password manager.

Keep an independent paper inventory. Record the generation number, UTC date, tool versions, user ID, both full fingerprints, capabilities, expiration dates, file names, and SHA-256 digests. Keep custody details private. Do not include passphrases in the inventory. Keep the latest inventory available even after the loss of one site.

## Start each role in isolation

Stop on any unexpected result, including a failed command, extra key or mismatch. The altered file in step 5 must fail signature verification.

For each offline, workstation or public-only role below, start a fresh Bash session in an empty private working directory. Keep that directory throughout the session. Before you receive files, run this block:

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

At each transfer, compare `sha256sum` output with the independent record before you use the files. Do not use short IDs, email addresses or values from the file under review. In each new session that needs the fingerprints, run `read -r primary` and `read -r sub`. Enter one full fingerprint per line from the paper inventory.

At the end of each session, run `gpgconf --homedir "$home" --kill all`. After the required copies pass their tests, retire temporary storage. File deletion alone does not reliably erase flash storage.

## 1. Create the disposable identity offline

On the offline computer, [start an isolated session](#start-each-role-in-isolation). These keys expire in one day. At the first prompt, enter the offline key passphrase. Record the full primary fingerprint from the listing. At `read`, enter that fingerprint.

```bash
g --quick-generate-key 'Fort Hamilton APT Rehearsal <test@example.invalid>' ed25519 cert 1d
g --fingerprint --list-secret-keys
read -r primary
g --quick-add-key "${primary:?}" ed25519 sign 1d
g --with-subkey-fingerprint --list-secret-keys
```

Expect one primary (`sec`) with `[C]` and one subkey (`ssb`) with `[S]`. Record the subkey fingerprint separately. A fingerprint identifies a key, not the organization that owns it. Export the public key and record its digest:

```bash
g --armor --export-options export-minimal --output public.asc --export "${primary:?}"
sha256sum public.asc
```

Keep the original offline session for step 2. In a separate clean, trusted environment, start a fresh public-only session. Transfer only `public.asc` to that environment:

```bash
g --with-subkey-fingerprint --show-keys public.asc
sha256sum public.asc
```

Compare both full fingerprints, user ID, capabilities, dates, and digest with the original paper inventory. Retain this verified public copy for the signing test. Do not derive the expected values from a restored backup.

## 2. Seal the backups offline

Keep the original revocation certificate offline. GnuPG creates it during key generation, but a secret key export does not include it. Anyone with the decrypted certificate can invalidate the identity without the primary passphrase.

In the original offline session, export the primary and all secret subkeys. Keep `full.pgp` in private scratch storage only. Use the backup passphrase for the first encryption and the revocation passphrase for the second.

```bash
g --output full.pgp --export-secret-keys "${primary:?}"
g --no-symkey-cache --cipher-algo AES256 --output backup.gpg --symmetric full.pgp
g --no-symkey-cache --cipher-algo AES256 --output revoke.gpg \
  --symmetric "$home/openpgp-revocs.d/$primary.rev"
sha256sum backup.gpg revoke.gpg
```

Before you simulate loss of the original keys:

1. Record the digests independently.
2. Copy `backup.gpg` and `public.asc` to each backup site.
3. Store redundant copies of `revoke.gpg` separately from the key backups.
4. Compare each copy with the inventory.
5. Label all rehearsal media as disposable.
6. Shut down the original session.
7. Set aside the original GnuPG directory and scratch files. Do not use them in the restore.

## 3. Restore from one backup

If exposure is possible, follow the [recovery rules](#recovery-and-publication-rules) instead of returning the old signer to service. An old backup can omit a revocation.

Start a [clean offline session](#start-each-role-in-isolation) with only the kit, inventory, unlock records, `public.asc` and one `backup.gpg`. Before you decrypt the backup, make sure that its generation and both file digests match the latest inventory.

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

Never transfer the first subkey export. It can still use the offline passphrase. On the restored offline computer, import it into a second temporary GnuPG directory. The `!` selects the exact subkey.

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

If the reply contains `ERR` or does not end in `OK`, stop. Clear the staged agent cache. Export again with only the new workstation passphrase. If that fails, stop before transfer.

```bash
gpgconf --homedir "$stage" --kill all
staged --output signer.pgp --export-secret-subkeys "${sub:?}"'!'
gpgconf --homedir "$stage" --kill all
sha256sum signer.pgp
```

Record the transfer digest privately. Send only `signer.pgp` and `public.asc` on dedicated encrypted media. Keep the restored offline session for step 6.

## 5. Prove signing and verification

Never enter the offline passphrase on the workstation. A separate GnuPG directory prevents accidental key selection, not compromise of the workstation account.

Start the [workstation session](#start-each-role-in-isolation). Only if both file digests match the independent record, import the files. The listing must show `sec#` and only the intended usable `ssb [S]`. If a usable primary appears, stop and treat the primary as exposed.

```bash
g --import public.asc
g --import signer.pgp
g --with-subkey-fingerprint --list-secret-keys
gpgconf --homedir "$home" --kill all
```

Do not use repository metadata from a release. Sign a harmless local challenge with the workstation passphrase:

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

Require success, identical content and exactly one `VALIDSIG` per signature. Its first fingerprint must equal `sub` and its last must equal `primary`. Reject expired or revoked keys and signatures. A `Good signature` message alone does not establish identity.

For the negative test, run `printf 'changed\n' > changed`. Then run `g --verify Release.gpg changed`. Expect a bad signature and a nonzero exit status.

## 6. Rehearse both revocations with disposable keys only

Never perform these tests on a permanent identity. Never upload the outputs.

To test replacement of a signing subkey:

1. In the restored offline session, run `g --edit-key "$primary"`.
2. Only if the sole disposable subkey fingerprint matches the inventory, use `key 1`.
3. Make sure that only that subkey has a selection mark.
4. Use `revkey` and approve revocation of the subkey only.
5. Choose the reason for revocation.
6. Use `save`.
7. Run `g --quick-add-key "$primary" ed25519 sign 1d`. This tests whether the restored primary can authorize a replacement.
8. Export a new public copy as in step 1 under a different filename.
9. Inspect it in another fresh public-only session. Expect a revoked old subkey, a new signing fingerprint and the same unrevoked primary. Reject the old signer even if the signature still passes the mathematical test.

To simulate total key loss, start another clean offline session with the original disposable `public.asc` and `revoke.gpg` only. Match both digests and the disposable primary fingerprint. Decrypt the certificate with its separate passphrase.

```bash
g --import public.asc
g --no-symkey-cache --output recovered.rev --decrypt revoke.gpg
```

If decryption fails, stop. The next command revokes the primary in this keyring. Remove GnuPG's protective colon only in the import stream:

```bash
sed 's/^:-----BEGIN/-----BEGIN/' recovered.rev | g --import
g --with-colons --list-keys "${primary:?}"
```

Require `pub:r:` for the expected primary. Record the date, operators, media tested, results, and unresolved failures without secrets. Shut down all test roles and retire all disposable material. A same-host simulation does not prove independent custody or offline recovery.

## Recovery and publication rules

These rules apply only if the project adopts self-hosted signing. Never return a retired or revoked signer to service.

If you know that the loss did not expose the key, repeat steps 3 through 5. Restore the latest verified backup offline. Provision only the signing subkey on a clean replacement workstation.

If you suspect that the workstation exposed the signing subkey, stop promotion. On the offline computer, select the affected subkey by fingerprint in `--edit-key` and revoke it. Certify a new subkey. Provision it on a rebuilt workstation. Distribute the updated public key and `.sources` through the independent channel. Do not rely on the suspect signer for that update.

If you lose the primary or suspect compromise, stop promotion. Apply the sealed revocation certificate to a verified public copy offline. Export and distribute the revoked public key. If revocation is impossible, warn users independently to remove the old trust root. Establish a new primary through a new ceremony and independent verification.

For a planned rotation, start at least 90 days before the key expires. Before you switch signers, distribute both subkeys. Test fresh and existing clients. For every key change, update the inventory and backups. Repeat the restore test. Keep the last verified backup until its replacement passes.

Before publication, authenticate the entire channel `.sources` file by an independent SHA-256 digest. Record its URL, suite, architecture, and embedded key. Clients with stale embedded keys need a manually authenticated replacement. Changing Pages alone does not update them.

For [promotion and Pages](apt-distribution.md#from-a-release-to-apt), pin the approved public key and allowed signing fingerprint outside the candidate changes. Require both signatures over the reviewed `Release`, matching package hashes, and fresh metadata. Keep the 90-day metadata lifetime and day-60 renewal separate from key rotation. Neither GitHub nor a restored key proves that a package came from the approved build.
