GO ?= go
PODMAN ?= podman

.PHONY: image
image:
	mkdir -p build
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOWORK=off GOTOOLCHAIN=local $(GO) build -mod=readonly -trimpath -buildvcs=false -o build/secret-api .
	$(PODMAN) --remote=false build --platform linux/amd64 --pull=never --network=none -t localhost/fort-secret-api:demo .
