VERSION := $(shell cat VERSION)
LDFLAGS := -s -w -X main.version=$(VERSION)
GO      := CGO_ENABLED=0 go
DIST    := dist

.PHONY: build test e2e ui-smoke dist openwrt android-core apple-core clean

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/spvpn-server ./server/cmd/spvpn-server
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/spvpn ./clients/linux/cmd/spvpn
	$(GO) build -trimpath -o bin/mobilepeer ./test/mobile/mobilepeer
	$(GO) build -trimpath -o bin/lapeer ./test/localapi/lapeer

test:
	go vet ./...
	go test -race ./...

# Needs root, iproute2, nftables and python3.
e2e: build
	sudo BIN=$(CURDIR)/bin ./test/e2e/run.sh

# Linux binaries, .deb packages and the AppImage for one architecture.
# Usage: make dist ARCH=amd64   (needs nfpm; the AppImage needs appimagetool)
ARCH ?= amd64
dist:
	mkdir -p $(DIST)
	GOARCH=$(ARCH) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/$(ARCH)/spvpn-server ./server/cmd/spvpn-server
	GOARCH=$(ARCH) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/$(ARCH)/spvpn ./clients/linux/cmd/spvpn
	tar -C $(DIST)/$(ARCH) -czf $(DIST)/spvpn-server_$(VERSION)_linux_$(ARCH).tar.gz spvpn-server
	tar -C $(DIST)/$(ARCH) -czf $(DIST)/spvpn_$(VERSION)_linux_$(ARCH).tar.gz spvpn
	rm -rf build/pkg && mkdir -p build/pkg && cp $(DIST)/$(ARCH)/spvpn $(DIST)/$(ARCH)/spvpn-server build/pkg/
	VERSION=$(VERSION) ARCH=$(ARCH) nfpm package -f packaging/nfpm-client.yaml -p deb -t $(DIST)/
	VERSION=$(VERSION) ARCH=$(ARCH) nfpm package -f packaging/nfpm-server.yaml -p deb -t $(DIST)/
	if [ "$(ARCH)" = amd64 ]; then VERSION=$(VERSION) BIN=$(DIST)/$(ARCH)/spvpn OUT=$(DIST) ./packaging/appimage/build.sh; fi

# OpenWrt .ipk packages for all targets (and the stage for .apk packages).
# .apk: run packaging/openwrt/build-apk.sh in alpine:3.23 (see the script).
openwrt:
	VERSION=$(VERSION) ./packaging/openwrt/build.sh $(DIST)/openwrt

clean:
	rm -rf bin build $(DIST)

# Go core for Android (needs gomobile, the Android SDK and NDK).
# -checklinkname=0: pion uses wlynxg/anet, which links to net.zoneCache on Android.
android-core:
	mkdir -p apps/spvpn/android/app/libs
	gomobile bind -v -target=android/arm,android/arm64,android/amd64 -androidapi 24 \
		-javapkg com.snatchpark.core -trimpath \
		-ldflags "-checklinkname=0 -s -w -X github.com/monarsh/snatchpark-vpn/core/mobile.version=$(VERSION)" \
		-o apps/spvpn/android/app/libs/spvpncore.aar ./core/mobile

# Go core for iOS and macOS (needs gomobile and Xcode, on macOS).
apple-core:
	mkdir -p apps/spvpn/apple/Frameworks
	gomobile bind -v -target=ios,iossimulator,macos -iosversion 15 \
		-trimpath -ldflags "-s -w -X github.com/monarsh/snatchpark-vpn/core/mobile.version=$(VERSION)" \
		-o apps/spvpn/apple/Frameworks/Spvpncore.xcframework ./core/mobile
