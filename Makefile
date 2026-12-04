GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION := v2.15.0
VERSION ?= development
PATCHED_SOPS = sh scripts/with-patched-sops.sh "$(GO)"

.PHONY: build test test-example test-interop test-compose-argv test-fort-up test-sops-patch vet verify install-lint lint fmt check check-test-env vuln clean

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(PATCHED_SOPS) "$(GO)" build -mod=readonly -trimpath -ldflags "-X main.version=$(VERSION)" -o fort ./cmd/fort

check-test-env:
	@if [ -e /etc/sops/audit.yaml ] || [ -L /etc/sops/audit.yaml ]; then \
		echo 'The sops executable on PATH can read /etc/sops/audit.yaml; use make test-sops-patch for isolated SOPS tests' >&2; exit 1; \
	fi

test: check-test-env
	$(PATCHED_SOPS) "$(GO)" test ./...

test-example:
	GOWORK=off "$(GO)" -C examples/secret-api test -mod=readonly ./...

test-interop: check-test-env
	FORT_REQUIRE_SOPS=1 $(PATCHED_SOPS) "$(GO)" test -count=1 -run '^TestCLIInterop$$' ./internal/secrets/sops

test-compose-argv:
	FORT_TEST_COMPOSE_ARGV=1 $(PATCHED_SOPS) "$(GO)" test -count=1 -v -run '^TestComposeProviderArgv$$' ./internal/project

test-fort-up: check-test-env build
	python3 examples/podman-secrets-smoke/fort-up.py

test-sops-patch:
	CGO_ENABLED=0 $(PATCHED_SOPS) sh scripts/check-sops-patch.sh "$(GO)"

vet:
	$(PATCHED_SOPS) "$(GO)" vet ./...

verify:
	$(GO) mod verify

install-lint:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint:
	"$(GOLANGCI_LINT)" config verify --config .golangci.yml
	CGO_ENABLED=0 $(PATCHED_SOPS) "$(GOLANGCI_LINT)" run --config .golangci.yml ./...

fmt:
	CGO_ENABLED=0 $(PATCHED_SOPS) "$(GOLANGCI_LINT)" fmt --config .golangci.yml

check: test test-example lint verify

vuln:
	$(PATCHED_SOPS) govulncheck ./...

clean:
	rm -f ./fort
