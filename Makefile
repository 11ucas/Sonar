BINARY     := sonar
PKG        := ./cmd/sonar
VERSION    ?= $(shell tr -d '[:space:]' < VERSION 2>/dev/null || echo 0.3.0)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
SONAR_GO_GCFLAGS := $(shell sed -n 's/^SONAR_GO_GCFLAGS="\(.*\)"/\1/p' packaging/go-build-flags.env)
LDFLAGS    := -s -w -X github.com/11ucas/sonar/internal/version.Version=$(VERSION) -X github.com/11ucas/sonar/internal/version.Commit=$(COMMIT) -X github.com/11ucas/sonar/internal/version.BuildDate=$(BUILD_DATE)

IOS_DESTINATION ?= platform=iOS Simulator,name=iPhone 17

.PHONY: all test e2e build build-linux build-macos-arm64 build-macos-amd64 build-windows-amd64 build-windows-arm64 package-macos package-linux package-windows package-all screenshots ios-core ios-build ios-test clean

all: test build

test:
	CGO_ENABLED=0 go test -v ./...

e2e:
	CGO_ENABLED=0 go test -tags=e2e -v -count=1 ./tests/e2e/...

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o bin/$(BINARY) $(PKG)

build-linux:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64 $(PKG)

build-macos-arm64:
	mkdir -p dist
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64 $(PKG)

build-macos-amd64:
	mkdir -p dist
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64 $(PKG)

build-windows-amd64:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe $(PKG)

build-windows-arm64:
	mkdir -p dist
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -trimpath $(SONAR_GO_GCFLAGS) -ldflags="$(LDFLAGS)" -o dist/$(BINARY)-windows-arm64.exe $(PKG)

package-macos:
	./packaging/macos/build-app.sh arm64 $(VERSION)
	./packaging/macos/build-app.sh amd64 $(VERSION)

package-linux:
	./packaging/linux/build-tarball.sh amd64 $(VERSION)
	./packaging/linux/build-tarball.sh arm64 $(VERSION)

package-windows:
	./packaging/windows/build-zip.sh amd64 $(VERSION)
	./packaging/windows/build-zip.sh arm64 $(VERSION)
	./packaging/windows/build-installer.sh amd64 $(VERSION)
	./packaging/windows/build-installer.sh arm64 $(VERSION)

package-all: package-macos package-linux package-windows
	cd dist && shasum -a 256 $$(ls -1 *.dmg *.zip *.exe *.tar.gz 2>/dev/null) > SHA256SUMS.txt

screenshots:
	SF_SNAPSHOT_DIR=$(CURDIR)/docs/screenshots CGO_ENABLED=0 go test -v -run TestRenderSnapshots ./internal/ui/mainwin

ios-core:
	./ios/build-core.sh "$(CURDIR)/ios/build/SonarCore.xcframework"

ios-build: ios-core
	cd ios && xcodebuild -project Sonar.xcodeproj -scheme Sonar -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath build/DerivedData MARKETING_VERSION="$(VERSION)" CODE_SIGNING_ALLOWED=NO build

ios-test: ios-core
	cd ios && xcodebuild test -project Sonar.xcodeproj -scheme Sonar -destination "$(IOS_DESTINATION)" -derivedDataPath build/DerivedData MARKETING_VERSION="$(VERSION)" CODE_SIGNING_ALLOWED=NO

clean:
	rm -rf bin dist ios/build
