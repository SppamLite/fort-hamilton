GO ?= go
VERSION ?= development
PATCHED_SOPS = sh scripts/with-patched-sops.sh "$(GO)"

.PHONY: build test test-interop test-sops-patch vet verify check check-test-env vuln clean

build:
	CGO_ENABLED=0 $(PATCHED_SOPS) "$(GO)" build -mod=readonly -trimpath -ldflags "-X main.version=$(VERSION)" -o fort ./cmd/fort

check-test-env:
	@if [ -e /etc/sops/audit.yaml ] || [ -L /etc/sops/audit.yaml ]; then \
		echo 'The sops executable on PATH can read /etc/sops/audit.yaml; use make test-sops-patch for isolated SOPS tests' >&2; exit 1; \
	fi

test: check-test-env
	$(PATCHED_SOPS) "$(GO)" test ./...

test-interop: check-test-env
	FORT_REQUIRE_SOPS=1 $(PATCHED_SOPS) "$(GO)" test -count=1 -run '^TestCLIInterop$$' ./internal/secrets/sops

test-sops-patch:
	CGO_ENABLED=0 $(PATCHED_SOPS) sh scripts/check-sops-patch.sh "$(GO)"

vet:
	$(PATCHED_SOPS) "$(GO)" vet ./...

verify:
	$(GO) mod verify

check: test vet verify

vuln:
	$(PATCHED_SOPS) govulncheck ./...

clean:
	rm -f ./fort
