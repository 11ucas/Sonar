BINARY := smart-finder
PKG    := ./cmd/smart-finder

.PHONY: all test build build-linux build-macos-arm64 build-macos-amd64 screenshots clean

all: test build

test:
	CGO_ENABLED=0 go test -v ./...

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/$(BINARY) $(PKG)

build-linux:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)-linux-amd64 $(PKG)

build-macos-arm64:
	mkdir -p dist
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)-darwin-arm64 $(PKG)

build-macos-amd64:
	mkdir -p dist
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)-darwin-amd64 $(PKG)

screenshots:
	SF_SNAPSHOT_DIR=$(CURDIR)/docs/screenshots CGO_ENABLED=0 go test -v -run TestRenderSnapshots ./internal/ui/mainwin

clean:
	rm -rf bin dist
