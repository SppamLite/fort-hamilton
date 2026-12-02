#!/bin/sh
set -eu

# Run under with-patched-sops.sh via make test-sops-patch.
go_cmd=$1
scratch=${FORT_SOPS_STAGE:?run via make test-sops-patch}

if ! command -v bwrap >/dev/null; then
    echo 'test-sops-patch requires bubblewrap (bwrap) to isolate /etc and networking' >&2
    exit 1
fi
if ! bwrap --unshare-net --ro-bind / / -- /bin/true; then
    echo 'test-sops-patch requires bubblewrap with mount and network namespace support' >&2
    exit 1
fi

mkdir "$scratch/bin"
"$go_cmd" build -o "$scratch/bin/sops" github.com/getsops/sops/v3/cmd/sops
"$go_cmd" build -trimpath -o "$scratch/bin/fort" ./cmd/fort
"$go_cmd" test -c -o "$scratch/adapter.test" ./internal/secrets/sops
"$go_cmd" test -c -o "$scratch/fort.test" ./cmd/fort

mkdir -p "$scratch/clean-etc" "$scratch/malformed-etc/sops" "$scratch/backend-etc/sops"
printf 'backends: [\n' > "$scratch/malformed-etc/sops/audit.yaml"
cat > "$scratch/backend-etc/sops/audit.yaml" <<'EOF'
backends:
  postgres:
    - connection_string: 'postgres://dummy:FORT_AUDIT_DUMMY_PASSWORD@localhost/%ZZ'
EOF

isolated() {
    fixture=$1
    shift
    bwrap --unshare-net --ro-bind / / --dev /dev --proc /proc \
        --bind "$scratch" "$scratch" --ro-bind "$fixture" /etc \
        --setenv PATH "$scratch/bin:$PATH" --setenv TMPDIR "$scratch" \
        --setenv FORT_REQUIRE_SOPS 1 -- "$@"
}

adapter_tests() (
    fixture=$1
    shift
    # Match go test's working directory for the checked-in example fixture.
    cd internal/secrets/sops
    isolated "$fixture" "$scratch/adapter.test" "$@"
)

cli_rejects() {
    if isolated "$1" "$scratch/bin/sops" --disable-version-check --version > "$scratch/cli.log" 2>&1; then
        echo 'patched SOPS CLI unexpectedly accepted an invalid audit configuration' >&2
        exit 1
    fi
    if ! grep -Fq "$2" "$scratch/cli.log"; then
        cat "$scratch/cli.log" >&2
        exit 1
    fi
    if grep -Fq 'FORT_AUDIT_DUMMY_PASSWORD' "$scratch/cli.log"; then
        echo 'patched SOPS CLI leaked the dummy credential in an audit error' >&2
        exit 1
    fi
}

echo 'Checking Fort startup and encrypted file creation with a malformed host audit configuration'
isolated "$scratch/malformed-etc" "$scratch/bin/fort" --help > /dev/null
isolated "$scratch/malformed-etc" "$scratch/fort.test" -test.run '^TestInit'
echo 'Checking Fort library tests with a malformed host audit configuration'
adapter_tests "$scratch/malformed-etc" -test.skip '^TestCLIInterop$'
echo 'Checking Fort library round trip with a configured audit backend'
adapter_tests "$scratch/backend-etc" -test.run '^TestRoundTripAndEdit$'
echo 'Checking that the SOPS CLI still loads and validates audit configuration'
cli_rejects "$scratch/malformed-etc" 'invalid SOPS audit configuration'
cli_rejects "$scratch/backend-etc" 'could not connect to SOPS audit database 1'
echo 'Checking interoperability against the patched SOPS CLI without an audit configuration'
adapter_tests "$scratch/clean-etc" -test.run '^TestCLIInterop$' -test.v
