build: capnp go-deps
	go build -tags "netgo osusergo" -ldflags="-extldflags=-static -s -w" -o build/mapd

docker:
	docker buildx build --platform linux/arm64 --load . -t pfeiferj/mapd:latest

dockerx86:
	docker buildx build --platform linux/amd64 --load . -t pfeiferj/mapd:latest

release: docker
	docker run --pull=never --platform linux/arm64 -v ./build:/build pfeiferj/mapd:latest cp mapd /build/mapd


format:
	gofumpt -l -w .

.PHONY: lint lint-deps
lint:
	golangci-lint run ./...

lint-deps:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

deps: go-deps capnp-deps format-deps lint-deps docker-deps

docker-deps:
	./scripts/install-docker.sh

docker-qemu-static:
	./scripts/docker-qemu-static.sh

go-deps: go.mod
	go get

capnp-deps:
	go install capnproto.org/go/capnp/v3/capnpc-go@v3.1.0-alpha.1
	git clone -b v3.1.0-alpha.1 https://github.com/capnproto/go-capnp ../go-capnp

format-deps:
	go install mvdan.cc/gofumpt@latest


GO_CAPNP_PATH ?= ../go-capnp/std

capnp: cereal/car/car.capnp.go cereal/custom/custom.capnp.go cereal/deprecated/deprecated.capnp.go cereal/log/log.capnp.go cereal/offline/offline.capnp.go

%.capnp.go: %.capnp
	capnp compile -I $(GO_CAPNP_PATH) -ogo $<
