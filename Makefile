IMAGE ?= pfeiferj/mapd:latest
PLATFORM ?= linux/arm64
BUILD_DIR := build
BINARY := $(BUILD_DIR)/mapd
LINT_VERSION := v2.15.0
CAPNP_MODULE := capnproto.org/go/capnp/v3
CAPNP_VERSION = $(shell go list -m -f '{{.Version}}' $(CAPNP_MODULE))
GO_CAPNP_PATH ?= $(shell go list -f '{{.Dir}}' $(CAPNP_MODULE))/std

.PHONY: build clean docker docker-amd64 dockerx86 release capnp
.PHONY: format format-check lint test vet check
.PHONY: deps go-deps capnp-deps lint-deps docker-deps docker-qemu-static

build: capnp
	go build -tags "netgo osusergo" -ldflags="-extldflags=-static -s -w" -o "$(BINARY)"

clean:
	rm -f -- "$(BINARY)"

docker:
	docker buildx build --platform "$(PLATFORM)" --load -t "$(IMAGE)" .

docker-amd64 dockerx86:
	$(MAKE) docker PLATFORM=linux/amd64

release: docker
	mkdir -p "$(BUILD_DIR)"
	@set -e; \
	container=$$(docker create --pull=never --platform "$(PLATFORM)" "$(IMAGE)"); \
	trap 'docker rm "$$container" >/dev/null' EXIT; \
	docker cp "$$container:/usr/local/app/mapd" "$(BINARY)"

format:
	golangci-lint fmt

format-check:
	golangci-lint fmt --diff

test:
	go test ./...

vet:
	go vet ./...

check: test vet lint

lint:
	golangci-lint run ./...

deps: capnp-deps lint-deps

go-deps:
	go mod download

capnp-deps: go-deps
	go install $(CAPNP_MODULE)/capnpc-go@$(CAPNP_VERSION)

lint-deps:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VERSION)

docker-deps:
	./scripts/install-docker.sh

docker-qemu-static:
	./scripts/docker-qemu-static.sh

capnp: $(addsuffix .go,$(wildcard cereal/*/*.capnp))

cereal/log/log.capnp.go: cereal/car/car.capnp cereal/custom/custom.capnp cereal/deprecated/deprecated.capnp

%.capnp.go: %.capnp
	capnp compile -I "$(GO_CAPNP_PATH)" -ogo "$<"
