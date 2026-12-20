GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION := v2.16.0
GORELEASER_VERSION := v2.20.6
GORELEASER_SHA256 := 73322553fcadde34cb79b8f889d97f08065d9eb33d54aa99a14500fd3c3def02
GORELEASER := .tools/goreleaser-$(GORELEASER_VERSION)
# Debian trixie-slim for the offline installer test.
APT_IMAGE := docker.io/library/debian@sha256:ab3b3c8c5159eebfca4376430132d53c4d425f869c765ecbe47177a030da575d
VERSION ?= development
export GOWORK := off

.PHONY: build release-snapshot release-build check-packages verify-apt promote-apt stage-homepage apt-check-installer test test-example test-compose-argv test-fort-up vet verify install-lint lint fmt check vuln clean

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

test-compose-argv:
	FORT_TEST_COMPOSE_ARGV=1 "$(GO)" test -mod=readonly -count=1 -v -run '^TestComposeProviderArgv$$' ./internal/project

test-fort-up: build
	python3 examples/podman-secrets-smoke/fort-up.py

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

vuln:
	govulncheck ./...

clean:
	rm -f ./fort
