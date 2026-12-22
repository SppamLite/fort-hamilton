GO ?= go
# Debian trixie-slim for the offline installer test.
APT_IMAGE := docker.io/library/debian@sha256:ab3b3c8c5159eebfca4376430132d53c4d425f869c765ecbe47177a030da575d
VERSION ?= development
export GOWORK := off

.PHONY: help release-snapshot release-build check-packages verify-apt promote-apt stage-homepage apt-check-installer test-compose-argv test-fort-up debian-acceptance

help:
	@echo "Run bb tasks to list maintenance tasks."

release-snapshot release-build:
	@set -e; \
	tool=$$(bb install-goreleaser); \
	"$$tool" check; \
	GO="$(GO)" "$$tool" release --clean --skip=publish $(if $(filter release-snapshot,$@),--snapshot)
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

test-compose-argv:
	FORT_TEST_COMPOSE_ARGV=1 "$(GO)" test -mod=readonly -count=1 -v -run '^TestComposeProviderArgv$$' ./internal/project

test-fort-up:
	bb build
	python3 examples/podman-secrets-smoke/fort-up.py

# Use the ordinary build unless the caller supplies an exact release executable.
DEBIAN_KIT ?= .tools/debian13-acceptance
debian-acceptance:
ifeq ($(strip $(DEBIAN_FORT)),)
	bb build
endif
	mkdir -p .tools
	mkdir -m 700 "$(DEBIAN_KIT)"
	cp -L -- "$(or $(DEBIAN_FORT),./fort)" "$(DEBIAN_KIT)/fort"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$(GO)" test -mod=readonly -trimpath -c \
		-o "$(DEBIAN_KIT)/fixtures.test" ./examples/podman-secrets-smoke
	cp examples/podman-secrets-smoke/fort-up.py examples/podman-secrets-smoke/offline.py "$(DEBIAN_KIT)/"
	cd "$(DEBIAN_KIT)" && sha256sum fort fixtures.test fort-up.py offline.py > SHA256SUMS
