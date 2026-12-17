# Fort encryption and independent recovery — version 1

**Review status:** new, application-specific composition of standard primitives. Obtain independent security review before production use. There is no signature, trusted revision counter, migration reader, or alternative key provider. The native build opens only Fort’s encrypted format (`<name>.fort.json` or legacy `.fort.json`). Recreate earlier environments manually on a trusted machine; keep the old encrypted files and their original keys separately until recovery and application delivery are verified.

For everyday use see [initialization, editing and deployment](../README.md#the-tui) and [Compose limits](compose-secrets.md). For implementation see [keys](../internal/identity), [wire format](../internal/secrets/format.go), [authentication](../internal/secrets/auth.go), [envelope](../internal/secrets/envelope.go), and [storage](../internal/secrets/store_linux.go).

## Key pair and trust boundary

**Create secrets** in the TUI generates a native age ML-KEM-768 + X25519 hybrid key pair using `filippo.io/age` v1.4.0. The suggested path is `$XDG_CONFIG_HOME/fort/keys/<name>.private`, normally `~/.config/fort/keys/<name>.private`. Choose a trusted directory outside the project. No public key file is needed. The private key file contains three `# ` comment lines (key name, UTC creation time, public key), then one native `AGE-SECRET-KEY-PQ-1…` line. Blank lines, comment lines, CR/LF/CRLF and surrounding horizontal ASCII whitespace are accepted. Comments and filenames are not trusted and can change. Input is bounded to 65,536 bytes; multiple keys, plugins and classical-only keys are not accepted.

**Key details** shows public metadata **without authenticating it**. Compute the fingerprint as the 64 lowercase hexadecimal digits of SHA-256 of the exact canonical lowercase `age1pq1…` public key text, ASCII bytes, without spaces, quotes or newline. Never use a name or a partial fingerprint to verify a key. Derive and compare the **entire** canonical public key. Never open a path inferred from a document field.

Transfer only the encrypted document alongside the trusted Compose configuration. Paste the private key at the masked prompt, never into a shell command. Press `Enter` after bracketed paste. With raw keystrokes (including some SSH/browser terminals), `Enter` inserts a newline and `Ctrl+]` submits instead. Press `↓` to show or hide the input. Leave it masked when anyone can see or record the terminal. `@path` is an explicit alternative for a private file outside the project (regular, mode `0600` or `0400`, no symlinks). Fort does not write pasted keys to disk. Do not enable terminal recording, Bubble Tea tracing or panic logs. Secure the clipboard, terminal and host; process memory, swap, core dumps and a compromised runtime can expose secrets. Clearing mutable buffers and dropping references cannot erase all Go strings, framework copies or internal cryptographic state.

## Exact JSON profile

An illustrative shape (the strings in angle brackets are **not** valid encodings):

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

- One UTF-8 JSON object, at most 16 MiB including whitespace. All fields shown are required, exactly once, with those spellings and types. No additional members, aliases, duplicate names at any depth, nulls, invalid UTF-8, escaped strings (including `\u`), BOM, trailing content other than JSON whitespace, or alternate number forms. Version is the integer token `1`. Version fixes all algorithms. Writers use the order shown, two-space indentation and final LF; readers ignore member order and whitespace. No timestamps in the document.
- `keyName`: 1–128 ASCII characters matching `[A-Za-z0-9._-]+`, except `.` and `..`; the private key marker `AGE-SECRET-KEY-` is reserved, case-insensitively, to prevent accidental disclosure. `publicKey`: at most 2,048 bytes, parse with `age.ParseHybridRecipient` and require exact equality to its `String()` output. `wrappedKey`: at most 4,096 **decoded** bytes.
- `env`: 0–4,096 members, variable names `[A-Za-z_][A-Za-z0-9_]*`, case-sensitive, at most 255 ASCII bytes each. Plain values are UTF-8 without NUL, at most 1 MiB each. Total name and plaintext bytes must not exceed 8 MiB. Count bytes, not runes. No normalization, trimming, shell expansion or line-ending conversion. An empty string is encrypted (28 decoded bytes), distinct from a missing entry. Sort entries by increasing unsigned name bytes.
- All Base64 is canonical, padded RFC 4648 standard alphabet (`+`, `/`), zero unused bits, no whitespace or line wrapping. Only value encodings have the literal `ENC[` prefix and `]` suffix. Decode each body strictly; require 28 through 1,048,604 bytes. Check aggregate size by subtracting 28 from each decoded length and adding name lengths **before** private-key work.

## Encryption and framing

`||` denotes byte concatenation. `U(n)` is a four-byte unsigned big-endian integer. `F(s) = U(byteLength(s)) || bytes(s)`. Quoted framing constants below are ASCII, with `\0` denoting one zero byte. Labels have no terminating zero.

1. Generate 32 independent uniform random bytes `M` with `crypto/rand`. Encrypt exactly `M` as a binary age v1 file using `age.Encrypt` for one hybrid public key, one `mlkem768x25519` stanza, no other stanzas or armor. Check write and close; Base64 the complete file for `wrappedKey`.
2. Run HKDF-SHA-256 (RFC 5869) twice, IKM `M`, no salt (equivalent to 32 zero bytes), output 32 bytes each. The exact info strings are `fort/v1/value-encryption` for `Kv` and `fort/v1/document-authentication` for `Ka`.
3. For each value use AES-256-GCM with `Kv`, fresh random 12-byte nonce, 16-byte tag, and `AAD = "fort/v1/value\0" || U(1) || F(variableName)`. Use Go's `cipher.NewGCMWithRandomNonce`: its external nonce argument is empty and its output is `nonce || ciphertext || tag`. Store `ENC[` followed by Base64 of this output followed by `]`.
4. Compute HMAC-SHA-256 with `Ka` over the following **bytes**, in order. Binary fields here use the exact **encoded text**, not decoded bytes. Include the `ENC[...]` delimiters. There are no delimiters, newlines or padding beyond the framing shown. Only `mac` itself is excluded. Base64 the full 32-byte result.

```text
"fort/v1/document\0" || U(1) ||
F(keyName) || F(publicKey) || F(wrappedKey) || U(number of entries) ||
for each sorted entry: F(variableName) || F(encodedValue)
```

### Unlock and recover

1. Bound and parse the full document as above. The name and fingerprint are untrusted prompts. Parse exactly one private key using `age.ParseHybridIdentity` and match the entire derived public key before attempting to unwrap.
2. Decode `wrappedKey`. Require a single hybrid stanza. Pass the binary file and matching private key to `age.Decrypt`. Consume the authenticated plaintext **through EOF**, with a read bound of 33 bytes, and require exactly 32 bytes, no trailing data and no read error. A hybrid-capable standard age tool can read the private key and decrypt this decoded file, but **not** the whole JSON document. Keep the recovered master key in memory, not in terminal output or a temporary file.
3. Derive `Kv` and `Ka`. Recompute the MAC from all protected fields and compare to the decoded MAC in constant time (`hmac.Equal`). Stop on any mismatch.
4. Authenticate and decrypt every `env` value using the original name's AAD. Validate the entire resulting environment. Do not expose partial results or start deployment on any failure. Even unselected entries must pass.
5. For launch, validate all selections before any state change. Empty strings are valid in the document, but Podman requires 1–511,999 bytes per selected secret. Fort streams each selected value on stdin, never as an argument or Compose interpolation. Compose receives references, not values. The temporary Podman delegate is a value-free executable wrapper. Podman can persist unencrypted secrets; see [lifecycle and cleanup](compose-secrets.md).

### Editing, durability and rotation

Ordinary edits authenticate the original, preserve `wrappedKey` and reuse ciphertext only for unchanged name/value pairs. Additions, renames and modifications receive fresh nonces. Delete removed entries. Recompute the MAC and verify the full proposed file, including recovered plaintext, before replacement. No logical change means no write. **Rename key** changes only `keyName` and `mac` in a normally formatted file; it does not rename either file.

**Never reach 2^32 encryptions with one `Kv`.** Rotate before one million value encryptions, including abandoned edits and all branches, copies and restored backups. The count is cumulative, not the current map size. There is no persistent global counter. Rotate before editing if the history is uncertain. **Rotate document** generates a new master key and re-encrypts every value for the same key pair. **Replace key pair** also replaces the pair. Confirm the destination, authenticate the old document and keep both keys until recovery has been tested.

Private file creation is exclusive (`0600`, new directories `0700`) and happens first. Back up that plaintext key securely and separately. If only the key was saved, keep it, check for an installed document and retry setup with a fresh destination if needed. Replacement uses a private same-directory encrypted temporary file, sync, close, revision recheck, atomic rename and directory sync. A sync warning after rename means the replacement is visible but crash durability is uncertain. Reopen before retrying. Symlinks are refused. Use trusted directories: advisory locks coordinate Fort processes but cannot exclude a malicious external writer racing the last rename. A hard crash may leave an encrypted temporary file or incomplete private file; verify recovery before removing anything.

**Limits of authentication:** key and variable names, public key, ciphertext lengths and unchanged entries are visible. Anyone with the public key can construct a *new valid document*. Entire older files can be replayed. Authenticate the distribution channel and revision independently. Historical files retain their original protection. After key compromise replace the key pair **and** revoke and rotate exposed application credentials, including any in backups, then redeploy. A new master alone is insufficient. Lost private keys have no recovery service.

## Independent vectors

See `TestFormatVectors` and `TestFingerprintVector`. All hex is lowercase. The following synthetic strings exercise framing only, not key parsing.

```text
M   = 000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f
Kv  = 3aedb2b4d8fa743c066a2b9f0b0fad1d70850f75724f0769a41cc9bb00cf9996
Ka  = 8d2411e54b0dfce1168e2f8809199a8c6578efb2324764893e2d605c5a2e5600
AAD for API_KEY = 666f72742f76312f76616c75650000000001000000074150495f4b4559
keyName=demo, publicKey=public, wrappedKey=wrapped, env={Z:ENC[z], A:ENC[a]}
MAC input = 666f72742f76312f646f63756d656e7400000000010000000464656d6f000000067075626c6963000000077772617070656400000002000000014100000006454e435b615d000000015a00000006454e435b7a5d
HMAC = 111bed4d03fd99f0f10c9134504a9e7d001a5243bef49a0ebfc54a1e0543c94c
```

For the public dummy `exampleKey` in [identity_test.go](../internal/identity/identity_test.go), derive the public key using `age-keygen -y` or the library. SHA-256 of the canonical public text **without** the output newline is `564771996f98c86d4938e20c04616f13ad51ec87705ed9e9f1e891812b78d57a`. Never use this test key for secrets.
