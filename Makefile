.PHONY: build test vet macos relay

build:
	go build -trimpath -o build/aerodesk-engine ./cmd/aerodesk-engine
	go build -trimpath -o build/aerodesk-client ./cmd/aerodesk-client

test:
	go test -race ./...
	npm --prefix web test

vet:
	go vet ./...

macos:
	./scripts/build-macos.sh

relay: build
	./build/aerodesk-engine relay --listen 127.0.0.1:3000
