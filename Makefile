GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION := v2.16.0
GORELEASER_VERSION := v2.20.6
GORELEASER_SHA256 := 73322553fcadde34cb79b8f889d97f08065d9eb33d54aa99a14500fd3c3def02
GORELEASER := .tools/goreleaser-$(GORELEASER_VERSION)
# Debian trixie-slim, shared by the repository builder and offline APT clients.
APT_IMAGE := docker.io/library/debian@sha256:ab3b3c8c5159eebfca4376430132d53c4d425f869c765ecbe47177a030da575d
# BusyBox 1.38.0, used only for the isolated Pages HTTP rehearsal.
APT_HTTP_IMAGE := docker.io/library/busybox@sha256:f97baa533a26513c453a362be331a43eb60214302f449c16571b23cea141dce4
VERSION ?= development
CHANNEL ?= testing
PATCHED_SOPS = sh scripts/with-patched-sops.sh "$(GO)"

.PHONY: build release-snapshot release-build apt-repo apt-check apt-check-keys apt-check-release apt-promote-check apt-pages-check apt-prepare test test-example test-interop test-compose-argv test-fort-up test-sops-patch vet verify install-lint lint fmt check check-test-env vuln clean

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(PATCHED_SOPS) "$(GO)" build -mod=readonly -trimpath -ldflags "-X main.version=$(VERSION)" -o fort ./cmd/fort

check-test-env:
	@if [ -e /etc/sops/audit.yaml ] || [ -L /etc/sops/audit.yaml ]; then \
		echo 'The sops executable on PATH can read /etc/sops/audit.yaml; use make test-sops-patch for isolated SOPS tests' >&2; exit 1; \
	fi

$(GORELEASER):
	@mkdir -p .tools
	@set -eu; \
	tmp=$$(mktemp -d .tools/download.XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	curl -fsSL --proto '=https' --max-time 120 -o "$$tmp/release.tar.gz" \
	  'https://github.com/goreleaser/goreleaser/releases/download/$(GORELEASER_VERSION)/goreleaser_Linux_x86_64.tar.gz'; \
	printf '%s  %s\n' '$(GORELEASER_SHA256)' "$$tmp/release.tar.gz" | sha256sum --strict -c -; \
	tar -xzf "$$tmp/release.tar.gz" -C "$$tmp" goreleaser; \
	mv "$$tmp/goreleaser" "$@"

release-snapshot release-build: $(GORELEASER)
	$(GORELEASER) check
	GO="$(GO)" $(PATCHED_SOPS) $(GORELEASER) release --clean --skip=publish $(if $(filter release-snapshot,$@),--snapshot)
	cd dist && sha256sum --strict -c SHA256SUMS

apt-repo:
	bash scripts/build-apt-repo.sh "$(APT_IMAGE)" dist/apt

apt-check:
	bash scripts/check-apt-repo.sh "$(APT_IMAGE)"

apt-check-keys:
	bash scripts/check-apt-keys.sh

apt-check-release apt-promote-check apt-pages-check apt-prepare: export VERSION := $(VERSION)
apt-check-release apt-promote-check apt-pages-check apt-prepare: export CHANNEL := $(CHANNEL)
apt-prepare:
	bash scripts/check-apt-release.sh "$(APT_IMAGE)" --prepare-only
apt-check-release apt-promote-check:
	bash scripts/check-apt-release.sh "$(APT_IMAGE)"

apt-pages-check:
	bash scripts/check-apt-release.sh "$(APT_IMAGE)" "$(APT_HTTP_IMAGE)"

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
