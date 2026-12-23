# Fort encryption and independent recovery, version 1

Fort uses its own format for `<name>.fort.json`. It combines standard encryption tools, but the format and implementation need independent security review before production use. A compatible [age](https://age-encryption.org/) tool can recover the document’s master key. It cannot decrypt the entire JSON file on its own.

For everyday use, see [unlock prompts](../README.md#unlock-prompts) and [key backup and recovery](../README.md#key-backup-and-recovery). This reference describes how to read, authenticate and write a version 1 document. The implementation covers [keys](../internal/identity), [JSON](../internal/secrets/format.go), [authentication](../internal/secrets/auth.go), [encryption](../internal/secrets/envelope.go) and [storage](../internal/secrets/store_linux.go).

## Key pair and trust boundary

Fort generates one native age hybrid key pair (ML-KEM-768 + X25519) with `filippo.io/age` v1.4.0 when you create or import a document. Keep the [private key](../README.md#create-an-encrypted-file) in a trusted directory outside the project. Fort needs no separate public key file and supports no other key provider.

Fort writes three `# ` comments to the private key file: the key name, UTC creation time and public key. The private key follows on one line that starts with `AGE-SECRET-KEY-PQ-1`.

Both `fort up` and `Up` in the menu use the [masked prompt](../README.md#unlock-prompts). Fort does not read private key files. Paste only the line that starts with `AGE-SECRET-KEY-PQ-1`, not the file path or its comments. The prompt accepts up to 65,536 bytes and ignores trailing ASCII spaces, tabs and line breaks. Fort rejects multiple keys, plugins and classical-only keys.

`Key details` shows public information before authentication. Never trust a filename, comment, key name or partial fingerprint. Never use a document field to infer a file path. Derive and compare the entire canonical public key.

To compute the fingerprint, take SHA-256 of the canonical lowercase `age1pq1…` text as ASCII bytes, without spaces, quotes or a newline. Express the result as 64 lowercase hexadecimal digits.

Transfer only the encrypted file to the trusted Compose project. Use the [masked prompt](../README.md#unlock-prompts), never a shell command. Fort does not write pasted keys to disk. Do not enable terminal recording, Bubble Tea tracing or panic logs. Protect the clipboard, terminal and host. Process memory, swap, core dumps and a compromised runtime can expose secrets. Clearing buffers and dropping references cannot erase all Go strings, framework copies or internal cryptographic state.

## Exact JSON profile

The file contains one UTF-8 JSON object of at most 16 MiB, including whitespace. The example shows the structure. Text in angle brackets stands for encoded data and is not valid input.

```json
{
  "version": 1,
  "encryption": {
    "keyName": "demo",
    "publicKey": "<canonical hybrid public key>",
    "wrappedKey": "<base64 of binary age file>"
  },
  "env": {
    "API_KEY": "ENC[<base64 of nonce || ciphertext || tag>]"
  },
  "mac": "<base64 of 32 bytes>"
}
```

Require each fixed field exactly once, with the spelling and type shown. Only the entries inside `env` vary. Reject unknown members, aliases, duplicate names at any depth, nulls, invalid UTF-8, escaped strings (including `\u`), a byte order mark and trailing content other than JSON whitespace.

| Field | Version 1 requirements |
| --- | --- |
| `version` | Use the integer token `1` only. It fixes all algorithms. Reject other number forms. |
| `keyName` | Use 1–128 ASCII characters matching `[A-Za-z0-9._-]+`, except `.` and `..`. To prevent accidental disclosure, reject `AGE-SECRET-KEY-` anywhere in the name, regardless of case. |
| `publicKey` | Limit the text to 2,048 bytes. Parse it with `age.ParseHybridRecipient`. Require an exact match with its `String()` output. |
| `wrappedKey` | Require a decoded age file of 1–4,096 bytes. |
| `env` | Allow 0–4,096 entries. Names are case-sensitive and must match `[A-Za-z_][A-Za-z0-9_]*` in at most 255 ASCII bytes. |
| `mac` | Encode the full 32-byte message authentication code (MAC). |

Writers use the field order above, two-space indentation and a final LF. Sort entries by increasing unsigned name bytes. Readers ignore member order and JSON whitespace. The file contains no timestamps.

Each plain value contains at most 1 MiB of printable ASCII (bytes `0x20` through `0x7E`). Preserve the bytes without normalization, trimming, or shell expansion. An encrypted empty string takes 28 decoded bytes and differs from a missing entry.

Use canonical padded Base64 with the RFC 4648 standard alphabet (`+`, `/`), zero unused bits and no whitespace or line wrapping. Only encrypted values use the literal `ENC[` prefix and `]` suffix. Decode each body strictly and require 28–1,048,604 bytes.

Before using the private key, subtract 28 from each decoded value length and add the name lengths. Reject totals above 8 MiB. Count bytes, not characters.

## Encryption and framing

`||` joins byte sequences. `U(n)` represents a four-byte unsigned big-endian integer. `F(s) = U(byteLength(s)) || bytes(s)`. Quoted constants use ASCII, and `\0` denotes one zero byte. Labels have no terminating zero.

1. Use `crypto/rand` to generate the master key `M` as 32 independent, uniformly random bytes. Use `age.Encrypt` to encrypt exactly `M` for one hybrid public key. Write a binary age v1 file with one `mlkem768x25519` stanza, no other stanzas and no armor. Make sure that both write and close succeed. Encode the complete file as Base64 for `wrappedKey`.
2. Run HKDF-SHA-256 (RFC 5869) twice with `M` as the input key material and no salt (equivalent to 32 zero bytes). Derive 32 bytes each. Use the exact info string `fort/v1/value-encryption` for `Kv` and `fort/v1/document-authentication` for `Ka`.
3. Encrypt each value with AES-256-GCM using `Kv`, a fresh random 12-byte nonce and a 16-byte tag. Set the additional authenticated data to `AAD = "fort/v1/value\0" || U(1) || F(variableName)`. Pass an empty external nonce to Go’s `cipher.NewGCMWithRandomNonce` implementation. It returns `nonce || ciphertext || tag`. Store `ENC[` followed by the Base64 output and `]`.
4. Compute HMAC-SHA-256 with `Ka` over the bytes below, in order. Use the exact encoded text for binary fields, not the decoded bytes. Include the `ENC[...]` delimiters. Add no other delimiters, newlines or padding. Exclude only `mac` itself. Encode the full 32-byte result as Base64.

```text
"fort/v1/document\0" || U(1) ||
F(keyName) || F(publicKey) || F(wrappedKey) || U(number of entries) ||
for each sorted entry: F(variableName) || F(encodedValue)
```

### Unlock and recover

Do not expose partial results or start deployment if any step fails. Keep the recovered master key in memory. Never send it to terminal output or a temporary file.

1. Apply the [size and format rules](#exact-json-profile) to the full document. Parse exactly one private key with `age.ParseHybridIdentity`. Before unwrapping, make sure that the entire derived public key matches.
2. Decode `wrappedKey`. Require a single hybrid stanza. `age.Decrypt` does not enforce this, so the reader must. Pass the binary file and matching key to `age.Decrypt`.
3. Read the authenticated plaintext through the end of the file with a limit of 33 bytes. Require exactly 32 bytes, no trailing data and no read error.
4. Derive `Kv` and `Ka`. Recompute the MAC from all protected fields. Compare it with the decoded MAC in constant time using `hmac.Equal`. Stop on any mismatch.
5. Authenticate and decrypt every `env` value with the AAD for its original name. Apply the environment limits to all entries, even those that no service selects.

Before changing any container or creating any Podman secret, make sure that all [selected values meet the launch limits](compose-secrets.md#empty-values-and-size-limits). Podman can store unencrypted secrets. See [how Fort passes and removes secrets](compose-secrets.md#naming-and-replacement).

### Editing, durability and rotation

Fort authenticates the original file and keeps `wrappedKey` on ordinary saves. It reuses ciphertext only for unchanged name/value pairs. It uses fresh nonces for new, renamed and modified variables and omits deleted entries. Before replacement, Fort recomputes the MAC and tests the entire proposed file, including the recovered plaintext. If nothing changed, it writes nothing. In a normally formatted file, `Rename key` changes only `keyName` and `mac`, not either filename.

Rotate before 1 million value encryptions with one `Kv`. Never reach `2^32`. Count encryptions across abandoned edits, branches, copies and restored backups, not the number of entries. Fort has no persistent global counter. If the history is uncertain, rotate before editing.

If the document changes after you open `Key details`, Fort stops the rename, rotation or replacement before it writes a new key or document. Open `Key details` again to review the new revision.

`Rotate document` generates a new master key and encrypts all values again for the same key pair. `Replace key pair` also replaces the pair. Review the destination and authenticate the old document. Keep both keys until you test recovery.

Fort creates the private key file first without overwriting an existing file. It uses `0600` for the file and `0700` for new directories. [Back up the plaintext key separately](../README.md#key-backup-and-recovery). Before Fort installs the encrypted file, it locks the project directory and checks for any name that ends in `.fort.json`. Even if concurrent setups use different filenames, only one can install a document. The other can leave an unused private key. Keep the keys separate. If only the key exists after an interruption, keep it and retry setup with a new destination.

To replace a document, Fort writes an encrypted temporary file with mode `0600` in the same directory. It syncs and closes that file, compares the original revision again, renames the temporary file atomically and syncs the directory. If the last sync fails, the new file is visible but may not survive a crash. On a [save retry](../README.md#editor-controls) without further edits, Fort checks the installed revision under the directory lock and retries the sync without rewriting the file. Only editor saves offer this retry. Rename, rotation and key replacement report the failure but cannot retry it.

If another process changed the file, Fort uses the current session key to authenticate the latest version. It compares each variable by name against the version you opened. A rename counts as a deletion and an addition. Fort combines independent edits in memory and asks you to [resolve conflicting changes](../README.md#editor-controls). If authentication or validation fails, Fort keeps your original draft.

Use trusted directories. Fort rejects symbolic links in private key and encrypted document paths. Its locks coordinate Fort processes but cannot stop an external writer from changing the file just before the final rename. A crash can leave an encrypted temporary file or an incomplete private key file. Test recovery before removing anything.

### What authentication does not prove

The key name, public key, variable names, ciphertext lengths and unchanged entries remain visible. The MAC is not a signature. Anyone with the public key can create a new valid document. Without a trusted revision counter, Fort also accepts an older valid file. Authenticate the distribution channel and revision independently.

Old copies still unlock with their original private keys. If a key leaks, [replace the pair and change exposed application credentials](../README.md#key-backup-and-recovery) before redeployment. A new master key alone does not solve this problem. No service can recover a lost private key.

## Reviewer brief

Review the version 1 format and its implementation before production use. The reviewer must not have written either one. Record the exact commit, your name, your findings and how each blocker was resolved under [review record](#review-record). A blocker is any flaw that exposes a key or value, accepts a changed document, loses data or a key, or deploys something other than what was approved.

### Scope

| In scope | Code |
| --- | --- |
| Keys and private key files | [`internal/identity`](../internal/identity) |
| Format, cryptography, storage and dotenv import | [`internal/secrets`](../internal/secrets) |
| Editor sessions and merge | [`internal/app`](../internal/app) |
| Unlock, paste handling and key changes | [`internal/tui`](../internal/tui) |
| Use of decrypted values at launch | [`internal/project`](../internal/project) |

Also check how Fort uses `filippo.io/age`, Bubble Tea and Ultraviolet. Auditing their internals, the Go cryptography packages, Podman, Compose and the release process is out of scope.

### Threat model

Protect the private key, the secret values and the integrity of each authenticated document.

Assume an attacker can:

- Read, change, replace or replay the encrypted document and other project files.
- Supply a hostile document or dotenv file, including oversized and malformed input.
- Change files while Fort is running, or interrupt Fort at any step.

The design does not protect against:

- A compromised host, deployment account, container runtime, terminal or clipboard.
- Recovery of secrets from process memory, swap or core dumps.
- A stolen private key.
- A new valid document made with the public key, or replay of an older one. See [what authentication does not prove](#what-authentication-does-not-prove).
- Podman keeping deployed values in plaintext.

Say whether these exclusions are acceptable, and whether any user-facing text promises more than Fort provides.

### Where to look first

1. **Unlock order:** [`unlock` and `unwrap`](../internal/secrets/envelope.go). No plaintext may escape before the key match, unwrap and MAC checks succeed.
2. **Framing and key separation:** [`derive`, `aad` and `mac`](../internal/secrets/auth.go). Look for two different documents that produce the same MAC input, and check the [nonce limit](#editing-durability-and-rotation), which Fort does not enforce.
3. **Parser:** [`parse`](../internal/secrets/format.go). It relies on `encoding/json/v2` to reject duplicate and unknown members.
4. **Replacement and interruption:** [`replace`, `install` and `Rotate`](../internal/secrets/store_linux.go). An external writer can still race the final rename. A new private key must be safe on disk before the document depends on it.
5. **Key and value input:** [`checkedInput`](../internal/tui/terminal_input.go) and [the unlock prompt](../internal/tui/unlock_prompt.go). The paste escape check is new. It can return no bytes and no error while it waits for the rest of a marker.
6. **Merge:** [`BeginMerge` and `finishMerge`](../internal/app/merge.go). Check deletions, renames, empty values and a failed directory sync.
7. **Launch:** [`launch_linux.go`](../internal/project/launch_linux.go). The approved document and Compose file must be the ones deployed.

Start with `bb check` and `bb race`. `TestAgeUnwrap` needs the `age` command and is skipped without it. Form your own view before you read the AI review record below.

## Review record

Neither AI review found a blocker. Neither replaces the [independent security review](roadmap.md#before-production-use).

### First review at `455829a`

| | |
| --- | --- |
| Date | 2026-12-23 |
| Revision | `455829a` |
| Reviewer | Claude Sonnet 5.6 in Zed, with two subagents |
| Methods | Code reading, a second reader and writer built from this document and compared with Fort, fault and race reproductions, short fuzz runs, `go test -race` and `govulncheck` |
| Blockers | None found |

| Finding | Severity | Resolution |
| --- | --- | --- |
| A merge after a failed directory sync cleared the pending warning. | Low | Fixed after `455829a` |
| Some escape sequences disappeared from pasted values without a warning. | Low | Fixed after `455829a`. Fort now rejects the value. |
| This document omitted the `wrappedKey` minimum, the key file modes and the need for an explicit stanza check. | Low | Fixed after `455829a` |
| Rename, rotation and key replacement cannot retry a failed directory sync. | Informational | Documented under [editing and durability](#editing-durability-and-rotation) |
| A delayed paste marker could change the value that Fort saved. | Low | Fixed after `22ad627`. Fort keeps split markers together. If it already handled the first byte as `Esc`, it rejects the late paste instead of applying it. The [terminal regression](../internal/acceptance/README.md#split-paste-over-ssh) passed locally and over loopback SSH. |

The original review did not cover power loss, SSH or the internals of `filippo.io/age` and the Go cryptography packages. The later SSH regression adds 350 ms pauses at marker boundaries. It does not test general network failures.

### External feedback at `852c0cf`

On 2026-12-23, Claude Opus 5.6 reviewed `852c0cf56bb34fa4af813f8935aab7252fad8145`. The non-test Go code matched v0.8.0. A separate reader built from this guide used the real `age` tool to decrypt both examples. The storage tests rejected all modified documents they tried. After 300 forced stops during saves and key replacement, a key on disk always opened the saved document.

The storage tests used a substitute for Fort’s `age` library. Three tests that needed the real library failed. The reviewer read the terminal and Compose code but could not run the full program. The launch tests used a simulated Podman. The review did not cover power loss, packaging or dependency internals.

A developer who did not write Fort also tried it on a ZimaBlade 7700 with Debian stable, Podman 5.4.2 and podman-compose 1.3. The developer reported no problems but did not record the steps or test an existing database volume, a reboot or a secret change.

The main finding was that `fort up` can start a database on a new, empty volume while the original data stays in the old volume. The [roadmap](roadmap.md#review-follow-up) tracks this and the five lower-severity findings.

## Independent vectors

See [`TestFormatVectors`](../internal/secrets/envelope_test.go) and [`TestFingerprintVector`](../internal/identity/identity_test.go). All hexadecimal text is lowercase. The synthetic strings below test framing only, not key parsing.

```text
M   = 000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f
Kv  = 3aedb2b4d8fa743c066a2b9f0b0fad1d70850f75724f0769a41cc9bb00cf9996
Ka  = 8d2411e54b0dfce1168e2f8809199a8c6578efb2324764893e2d605c5a2e5600
AAD for API_KEY = 666f72742f76312f76616c75650000000001000000074150495f4b4559
keyName=demo, publicKey=public, wrappedKey=wrapped, env={Z:ENC[z], A:ENC[a]}
MAC input = 666f72742f76312f646f63756d656e7400000000010000000464656d6f000000067075626c6963000000077772617070656400000002000000014100000006454e435b615d000000015a00000006454e435b7a5d
HMAC = 111bed4d03fd99f0f10c9134504a9e7d001a5243bef49a0ebfc54a1e0543c94c
```

Never use the public dummy `exampleKey` from [identity_test.go](../internal/identity/identity_test.go) for secrets. Derive its public key with `age-keygen -y` or the library. The SHA-256 digest of the canonical public text without the output newline is `564771996f98c86d4938e20c04616f13ad51ec87705ed9e9f1e891812b78d57a`.
