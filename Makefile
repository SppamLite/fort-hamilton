GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION := v2.16.0
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
GORELEASER_VERSION := v2.20.6
GORELEASER_SHA256 := 73322553fcadde34cb79b8f889d97f08065d9eb33d54aa99a14500fd3c3def02
GORELEASER := .tools/goreleaser-$(GORELEASER_VERSION)
SHELLCHECK_VERSION := v0.12.0
SHELLCHECK_SHA256 := 11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e
SHELLCHECK := .tools/shellcheck-$(SHELLCHECK_VERSION)
SHFMT_VERSION := v3.15.0
SHFMT_SHA256 := f2492d84c0608cccadabf7b1f94f0b669352f17c5d19ecac5f1418b6835f5e41
SHFMT := .tools/shfmt-$(SHFMT_VERSION)
# The public installer's pin and fixture assignments must start in column one.
DEV_SHELL := scripts/*.sh examples/*/*.sh internal/project/delegate.sh
# Debian trixie-slim for the offline installer test.
APT_IMAGE := docker.io/library/debian@sha256:ab3b3c8c5159eebfca4376430132d53c4d425f869c765ecbe47177a030da575d
VERSION ?= development
export GOWORK := off

.PHONY: build release-snapshot release-build check-packages verify-apt promote-apt stage-homepage apt-check-installer test test-example race test-compose-argv test-fort-up debian-acceptance vet verify install-lint lint fmt check check-shell fmt-shell vuln clean

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$(GO)" build -mod=readonly -trimpath -ldflags "-X main.version=$(VERSION)" -o fort ./cmd/fort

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
	GO="$(GO)" $(GORELEASER) release --clean --skip=publish $(if $(filter release-snapshot,$@),--snapshot)
	cd dist && sha256sum --strict -c SHA256SUMS

check-packages:
	"$(GO)" run -mod=readonly ./cmd/dev check-packages $${TAG+"$$TAG"}

verify-apt promote-apt: export VERSION := $(VERSION)
verify-apt:
	"$(GO)" run -mod=readonly ./cmd/dev verify-apt $${CLOUDSMITH_DEB+"$$CLOUDSMITH_DEB"}

promote-apt:
ifeq ($(origin CONFIRM),command line)
	"$(GO)" run -mod=readonly ./cmd/dev promote-apt --confirm "$$CONFIRM"
else
	"$(GO)" run -mod=readonly ./cmd/dev promote-apt
endif

stage-homepage:
	"$(GO)" run -mod=readonly ./cmd/dev stage-homepage "$$SITE"

apt-check-installer:
	bash scripts/test-apt-installer.sh "$(APT_IMAGE)"

test:
	"$(GO)" test -mod=readonly ./...

test-example:
	"$(GO)" -C examples/secret-api test -mod=readonly ./...

race:
	CGO_ENABLED=1 "$(GO)" test -mod=readonly -race ./...
	CGO_ENABLED=1 "$(GO)" -C examples/secret-api test -mod=readonly -race ./...

test-compose-argv:
	FORT_TEST_COMPOSE_ARGV=1 "$(GO)" test -mod=readonly -count=1 -v -run '^TestComposeProviderArgv$$' ./internal/project

test-fort-up: build
	python3 examples/podman-secrets-smoke/fort-up.py

# Use the ordinary build unless the caller supplies an exact release executable.
DEBIAN_KIT ?= .tools/debian13-acceptance
debian-acceptance: $(if $(DEBIAN_FORT),,build)
	mkdir -p .tools
	mkdir -m 700 "$(DEBIAN_KIT)"
	cp -L -- "$(or $(DEBIAN_FORT),./fort)" "$(DEBIAN_KIT)/fort"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$(GO)" test -mod=readonly -trimpath -c \
		-o "$(DEBIAN_KIT)/fixtures.test" ./examples/podman-secrets-smoke
	cp examples/podman-secrets-smoke/fort-up.py examples/podman-secrets-smoke/offline.py "$(DEBIAN_KIT)/"
	cd "$(DEBIAN_KIT)" && sha256sum fort fixtures.test fort-up.py offline.py > SHA256SUMS

vet:
	"$(GO)" vet -mod=readonly ./...

verify:
	$(GO) mod verify

install-lint:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint:
	"$(GOLANGCI_LINT)" config verify --config .golangci.yml
	CGO_ENABLED=0 "$(GOLANGCI_LINT)" run --config .golangci.yml ./...

fmt:
	CGO_ENABLED=0 "$(GOLANGCI_LINT)" fmt --config .golangci.yml

check: test test-example lint verify

$(SHELLCHECK):
	@mkdir -p .tools
	@set -eu; \
	tmp=$$(mktemp -d .tools/download.XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	curl -fsSL --proto '=https' --max-time 120 -o "$$tmp/shellcheck.tar.gz" \
	  'https://github.com/koalaman/shellcheck/releases/download/$(SHELLCHECK_VERSION)/shellcheck-$(SHELLCHECK_VERSION).linux.x86_64.tar.gz'; \
	printf '%s  %s\n' '$(SHELLCHECK_SHA256)' "$$tmp/shellcheck.tar.gz" | sha256sum --strict -c -; \
	tar -xzf "$$tmp/shellcheck.tar.gz" -C "$$tmp" shellcheck-$(SHELLCHECK_VERSION)/shellcheck; \
	mv "$$tmp/shellcheck-$(SHELLCHECK_VERSION)/shellcheck" "$@"

$(SHFMT):
	@mkdir -p .tools
	@set -eu; \
	tmp=$$(mktemp -d .tools/download.XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	curl -fsSL --proto '=https' --max-time 120 -o "$$tmp/shfmt" \
	  'https://github.com/mvdan/sh/releases/download/$(SHFMT_VERSION)/shfmt_$(SHFMT_VERSION)_linux_amd64'; \
	printf '%s  %s\n' '$(SHFMT_SHA256)' "$$tmp/shfmt" | sha256sum --strict -c -; \
	chmod 755 "$$tmp/shfmt"; \
	mv "$$tmp/shfmt" "$@"

check-shell: $(SHELLCHECK) $(SHFMT)
	# The client supplies /etc/os-release and the caller opens /dev/tty before sudo.
	$(SHELLCHECK) --norc -e SC1091,SC2024 docs/install.sh
	$(SHELLCHECK) --norc -x -P SCRIPTDIR $(DEV_SHELL)
	$(SHFMT) -d -i 4 -ci $(DEV_SHELL)

fmt-shell: $(SHFMT)
	$(SHFMT) -w -i 4 -ci $(DEV_SHELL)

vuln:
	CGO_ENABLED=0 "$(GO)" run $(GOVULNCHECK) -test ./...
	CGO_ENABLED=0 "$(GO)" run $(GOVULNCHECK) -C examples/secret-api -test ./...

clean:
	rm -f ./fort
