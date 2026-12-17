# Native encryption: local measurements

Comparison with `f968bf2` on Linux amd64, Go 1.27.5, AMD Custom APU 0932. These are local measurements, not published artifacts or performance guarantees. Both snapshots used the pinned GoReleaser v2.20.6 `make release-snapshot` in isolated copies, same version `v0.4.0-rc.3-snapshot.f968bf2`, `CGO_ENABLED=0`, `linux_amd64_v1`, `-mod=readonly -trimpath`, version-only linker flags, no stripping. The baseline used its required patch. The archive includes the applicable notices and any required source distribution, not just a compressed executable.

| Metric | Baseline | Native |
| --- | ---: | ---: |
| `fort` bytes | 67,689,663 | 9,912,107 (−85.36%) |
| `.tar.gz` bytes | 30,645,819 | 5,463,292 (−82.17%) |
| Direct requirements | 9 | 8 |
| Transitive modules | 358 | 32 |
| Modules linked into binary | 141 | 24 |
| Package dependency closure | 1,083 | 212 |
| SOPS module | v3.13.3 | absent |

Direct count: non-indirect `go mod edit -json` requirements. Transitive: `go list -m all` less the main module and direct requirements. Linked modules: `dep` records in `go version -m` (excluding main). Packages: `go list -deps ./cmd/fort`, including standard library and main, not a count of symbols surviving linker elimination. AWS, Azure, Google Cloud/KMS, Vault and gRPC dependencies disappeared. The legacy Compose selector spelling remains solely to preserve existing configurations.

## In-memory benchmarks

One local run, `go test -run '^$' -bench . -benchtime=750ms -benchmem ./internal/identity ./internal/secrets`. Key generation is measured separately. No disk, terminal or container I/O. Sorted variable names `VAR_0000` onward, each value 32 ASCII bytes. Single edit appends `!` to the first value, multiple edits to the first 2, 10 or 100 values respectively. Each edit starts from the same authenticated input bytes. Creates and edits include opening and verifying the resulting document; rotation includes unlocking the old one and verifying the new one for the same key pair. The baseline used a temporary matching harness around the prior codec, with a decrypt-and-compare after each write; there was no comparable rotation API. Timings vary with host load, especially at low counts. The new key type and additional checks cost more on small environments; the larger examples benefited from much lower serialization costs.

| Operation | Variables | Baseline ms/op | Native ms/op | Baseline B/op | Native B/op | Baseline allocs/op | Native allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Key generation | — | 0.110 | 0.161 | 440 | 15,153 | 11 | 15 |
| Create | 10 | 0.687 | 1.073 | 300,058 | 340,278 | 1,356 | 871 |
| Decrypt | 10 | 0.332 | 0.586 | 209,955 | 243,280 | 675 | 449 |
| Single edit | 10 | 0.773 | 1.234 | 495,129 | 504,661 | 1,850 | 1,000 |
| Multiple edits | 10 | 0.805 | 1.014 | 496,759 | 505,233 | 1,851 | 1,007 |
| Rotate | 10 | — | 1.429 | — | 584,868 | — | 1,322 |
| Create | 100 | 2.812 | 1.604 | 2,676,293 | 492,303 | 6,084 | 3,167 |
| Decrypt | 100 | 1.266 | 1.101 | 438,654 | 317,197 | 2,667 | 1,661 |
| Single edit | 100 | 3.959 | 1.713 | 3,095,945 | 697,455 | 8,566 | 3,877 |
| Multiple edits | 100 | 3.916 | 1.660 | 3,096,467 | 702,034 | 8,566 | 3,941 |
| Rotate | 100 | — | 2.074 | — | 814,709 | — | 4,830 |
| Create | 1,000 | 65.974 | 5.994 | 179,755,636 | 2,518,907 | 53,086 | 25,756 |
| Decrypt | 1,000 | 10.203 | 2.816 | 2,765,592 | 1,188,775 | 22,495 | 13,413 |
| Single edit | 1,000 | 65.841 | 7.486 | 182,500,307 | 3,316,659 | 75,399 | 31,922 |
| Multiple edits | 1,000 | 65.712 | 9.253 | 182,528,414 | 3,377,460 | 75,398 | 32,617 |
| Rotate | 1,000 | — | 11.431 | — | 3,828,616 | — | 39,182 |

## Deployment boundary

The [offline PTY rehearsal](../examples/podman-secrets-smoke/README.md#offline-cli-rehearsal-no-containers) passed using a closed PATH and stub runtime. It checks the bytes received on secret stdin, not a running application. The optional `make test-compose-argv` probe failed identically on both revisions with `podman-compose` 1.6.0: ordinary inherited and interpolated Compose values appeared in argv. Fort deliberately does not use that path for encrypted values. No real deployment, Cockpit/SSH session or live container was used in this comparison.
