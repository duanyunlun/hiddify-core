.ONESHELL:
PRODUCT_NAME=hiddify-core
BASENAME=$(PRODUCT_NAME)
BINDIR=bin
LIBNAME=$(PRODUCT_NAME)
CLINAME=HiddifyCli
WIN_CLINAME=HiddifyCore

BRANCH=$(shell git branch --show-current)
VERSION=$(shell git describe --tags --always 2>/dev/null || echo "0.1.0")
ifeq ($(OS),Windows_NT)
Not available for Windows! use bash in WSL
endif

# Build tags aligned with official upstream sing-box (with_dhcp for local/dhcp DNS, with_grpc for v2ray/gRPC, etc.).
CORE_TAGS=with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api,with_grpc,with_dhcp,tfogo_checklinkname0,badlinkname,grpcnotrace
PROTOCOL_TAGS=
SERVICE_TAGS=with_tailscale
NAIVE ?= 0
SMALL ?= 0
EXTRA_TAGS ?=

empty :=
space := $(empty) $(empty)
comma := ,
tags = $(subst $(space),$(comma),$(strip $(1)))
COMMON_TAGS=$(call tags,$(CORE_TAGS) $(PROTOCOL_TAGS) $(SERVICE_TAGS) $(EXTRA_TAGS))
TAGS=$(COMMON_TAGS)
CLI_TAGS=$(COMMON_TAGS)
IOS_ADD_TAGS=with_low_memory
MACOS_ADD_TAGS=
WINDOWS_ADD_TAGS=with_purego

# Inject official upstream sing-box version into constant.Version.
SINGBOX_VERSION := $(shell go list -m -f '{{.Version}}' github.com/sagernet/sing-box 2>/dev/null | sed 's/^v//')
ifeq ($(strip $(SINGBOX_VERSION)),)
SINGBOX_VERSION := unknown
endif

ifeq ($(strip $(HIDDIFY_BUILD_ID)),)
HIDDIFY_BUILD_ID := $(shell (uuidgen 2>/dev/null || openssl rand -hex 16) | tr '[:upper:]' '[:lower:]' | tr -d '\n')
endif
HIDDIFY_COMMIT ?= $(shell git rev-parse --short=7 HEAD 2>/dev/null || echo "unknown")

EMBED_LDFLAGS=-X github.com/sagernet/sing-box/constant.Version=$(strip $(SINGBOX_VERSION)) \
	-X github.com/hiddify/hiddify-core/v2/hcore/buildid.ID=$(strip $(HIDDIFY_BUILD_ID)) \
	-X github.com/hiddify/hiddify-core/v2/hcommon/constants.commit=$(strip $(HIDDIFY_COMMIT)) \
	-X github.com/hiddify/hiddify-core/v2/hcommon/constants.Version=$(strip $(VERSION))

LINKNAME_LDFLAGS=-checklinkname=0
LDFLAGS=-w -s $(LINKNAME_LDFLAGS) -buildid= -X runtime.godebugDefault=multipathtcp=0,tlssha1=1 $(EMBED_LDFLAGS)
WINDOWS_LDFLAGS=-w $(LINKNAME_LDFLAGS) -buildid= -X runtime.godebugDefault=multipathtcp=0,tlssha1=1 $(EMBED_LDFLAGS)

ANDROID_LDFLAGS='-extldflags=-Wl,--pack-dyn-relocs=android,--icf=safe,--gc-sections,-O2'
GOBUILDLIB=CGO_ENABLED=1 go build -trimpath -ldflags="$(LDFLAGS)" -buildmode=c-shared
GOBUILDSRV=CGO_ENABLED=1 go build -ldflags="$(LDFLAGS)" -trimpath -tags $(TAGS)
GOBUILDLIB_WINDOWS=CGO_ENABLED=1 go build -trimpath -ldflags="$(WINDOWS_LDFLAGS)" -buildmode=c-shared

GO_WINRES_VERSION=v0.3.3
WIN_FILE_VERSION=$(shell printf '%s\n' "$(VERSION)" | sed -E 's/^v//; s/-([0-9]+)-g[0-9a-f]+.*$$/.\1/; s/[^0-9.].*$$//; s/\.+$$//' | awk -F. '{ printf "%d.%d.%d.%d", $$1, $$2, $$3, $$4 }')

.PHONY: protos kotlinc android ios macos macos-tunnel macos-lite test windows-winres windows-amd64 prepare clean release

protos:
	go install github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc@latest
	protoc --go_opt=paths=source_relative --go-grpc_opt=paths=source_relative --go_out=./ --go-grpc_out=./ $(shell find v2 -name "*.proto")
	protoc --doc_out=./docs --doc_opt=markdown,hiddifyrpc.md $(shell find v2 -name "*.proto")

FFI_BUILD=go tool sing-ffi build platform/ffi/ffi.json --set "OUT=$(abspath $(BINDIR))" \
	--set "TAGS=$(TAGS)" --set "APPLE_TAGS=$(IOS_ADD_TAGS)" --set "MACOS_TAGS=$(MACOS_ADD_TAGS)" \
	--set "LDFLAGS=$(LDFLAGS)"

KOTLIN_VERSION=2.4.10
KOTLIN_SHA256=473dd66c7a3ef4b182065b3da670466c1bf2773a9dbb0ed8b33a39fe9d4f876d
KOTLINC_HOME=$(abspath .kotlinc/kotlinc)

$(KOTLINC_HOME)/bin/kotlinc:
	mkdir -p .kotlinc
	curl -fsSL --retry 3 -o .kotlinc/kotlin.zip https://github.com/JetBrains/kotlin/releases/download/v$(KOTLIN_VERSION)/kotlin-compiler-$(KOTLIN_VERSION).zip
	echo "$(KOTLIN_SHA256)  .kotlinc/kotlin.zip" | sha256sum -c -
	rm -rf $(KOTLINC_HOME) && unzip -q -d .kotlinc .kotlinc/kotlin.zip && rm .kotlinc/kotlin.zip

kotlinc:
	@command -v kotlinc >/dev/null || $(MAKE) $(KOTLINC_HOME)/bin/kotlinc

android: prepare kotlinc
	mkdir -p $(BINDIR)
	PATH="$$PATH:$(KOTLINC_HOME)/bin" $(FFI_BUILD) --set "LDFLAGS=$(LDFLAGS) $(ANDROID_LDFLAGS)" --platform android

ios: prepare
	mkdir -p $(BINDIR)
	$(FFI_BUILD) --platform ios

test:
	go test -tags "$(COMMON_TAGS)" -ldflags=-checklinkname=0 ./v2/...

windows-winres:
	go install github.com/tc-hib/go-winres@$(GO_WINRES_VERSION)
	rm -f ./platform/desktop/rsrc_windows_*.syso ./cmd/launcher/*_windows_*.syso ./cmd/bydll/rsrc_windows_*.syso ./cmd/bydll/cli.syso
	echo "Windows PE file version: $(WIN_FILE_VERSION) (from $(VERSION))"
	$$(go env GOPATH)/bin/go-winres make --in ./release/winres/core.json --out ./platform/desktop/rsrc --arch amd64 --file-version "$(WIN_FILE_VERSION)" --product-version "$(WIN_FILE_VERSION)"
	$$(go env GOPATH)/bin/go-winres make --in ./release/winres/cli.json --out ./cmd/launcher/cli --arch amd64 --file-version "$(WIN_FILE_VERSION)" --product-version "$(WIN_FILE_VERSION)"
	$$(go env GOPATH)/bin/go-winres make --in ./release/winres/admin.json --out ./cmd/launcher/admin --arch amd64 --file-version "$(WIN_FILE_VERSION)" --product-version "$(WIN_FILE_VERSION)"
	$$(go env GOPATH)/bin/go-winres make --in ./release/winres/corelauncher.json --out ./cmd/launcher/core --arch amd64 --file-version "$(WIN_FILE_VERSION)" --product-version "$(WIN_FILE_VERSION)"
	ls -la ./platform/desktop/rsrc_windows_amd64.syso ./cmd/launcher/cli_windows_amd64.syso ./cmd/launcher/admin_windows_amd64.syso ./cmd/launcher/core_windows_amd64.syso

windows-amd64: prepare windows-winres
	mkdir -p $(BINDIR)
	rm -rf $(BINDIR)/$(LIBNAME).dll $(BINDIR)/$(LIBNAME).h $(BINDIR)/$(WIN_CLINAME).exe $(BINDIR)/HiddifyCli.exe $(BINDIR)/HiddifyAdmin.exe $(BINDIR)/HiddifyCoreEngine.exe $(BINDIR)/core
	env GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc $(GOBUILDLIB_WINDOWS) -tags $(TAGS),$(WINDOWS_ADD_TAGS) -o $(BINDIR)/$(LIBNAME).dll ./platform/desktop
	x86_64-w64-mingw32-gcc -O2 -Wall -mconsole -o $(BINDIR)/$(WIN_CLINAME).exe ./cmd/launcher/main.c ./cmd/launcher/cli_windows_amd64.syso -L $(BINDIR) -l:$(LIBNAME).dll -lshell32
	x86_64-w64-mingw32-gcc -O2 -Wall -mwindows -municode -DHIDDIFY_LAUNCHER_GUI -o $(BINDIR)/HiddifyAdmin.exe ./cmd/launcher/main.c ./cmd/launcher/admin_windows_amd64.syso -L $(BINDIR) -l:$(LIBNAME).dll -lshell32
	x86_64-w64-mingw32-gcc -O2 -Wall -mwindows -municode -DHIDDIFY_LAUNCHER_GUI -o $(BINDIR)/HiddifyCoreEngine.exe ./cmd/launcher/main.c ./cmd/launcher/core_windows_amd64.syso -L $(BINDIR) -l:$(LIBNAME).dll -lshell32
	if [ ! -f $(BINDIR)/$(LIBNAME).dll -o ! -f $(BINDIR)/$(WIN_CLINAME).exe -o ! -f $(BINDIR)/HiddifyAdmin.exe -o ! -f $(BINDIR)/HiddifyCoreEngine.exe ]; then \
		echo "Error: $(LIBNAME).dll, $(WIN_CLINAME).exe, HiddifyAdmin.exe or HiddifyCoreEngine.exe missing"; \
		exit 1; \
	fi

linux-%:
	$(MAKE) ARCH=$* build-linux

build-linux: prepare
	set -e
	mkdir -p $(BINDIR)/lib
	FINAL_TAGS=$(TAGS); \
	if [ "$${VARIANT}" = "musl" ]; then \
		FINAL_TAGS=$${FINAL_TAGS},with_musl; \
	elif [ "$${VARIANT}" = "purego" ]; then \
		FINAL_TAGS="$${FINAL_TAGS},with_purego"; \
	fi; \
	echo "FinalTags: $$FINAL_TAGS"; \
	GOOS=linux GOARCH=$(ARCH) $(GOBUILDLIB) -tags $${FINAL_TAGS} -o $(BINDIR)/lib/$(LIBNAME).so ./platform/desktop
	mkdir -p lib
	cp $(BINDIR)/lib/$(LIBNAME).so ./lib/$(LIBNAME).so
	GOOS=linux GOARCH=$(ARCH) CGO_LDFLAGS="-L./lib -l:$(LIBNAME).so -Wl,-rpath,\$$ORIGIN/lib -fuse-ld=lld" $(GOBUILDSRV) -o $(BINDIR)/$(CLINAME) ./cmd/bydll
	rm -rf ./lib/*.so
	chmod +x $(BINDIR)/$(CLINAME)
	if [ ! -f $(BINDIR)/lib/$(LIBNAME).so -o ! -f $(BINDIR)/$(CLINAME) ]; then \
		echo "Error: $(LIBNAME).so or $(CLINAME) not built"; \
		exit 1; \
	fi

macos-amd64:
	env GOOS=darwin GOARCH=amd64 CGO_CFLAGS="-mmacosx-version-min=13.0 -O2" CGO_LDFLAGS="-mmacosx-version-min=13.0 -O2 -Wl,-no_warn_duplicate_libraries" CGO_ENABLED=1 go build -trimpath -ldflags="$(LDFLAGS)" -tags $(call tags,$(TAGS) $(MACOS_ADD_TAGS)) -buildmode=c-shared -o $(BINDIR)/$(LIBNAME)-amd64.dylib ./platform/desktop

macos-arm64:
	env GOOS=darwin GOARCH=arm64 CGO_CFLAGS="-mmacosx-version-min=13.0 -O2" CGO_LDFLAGS="-mmacosx-version-min=13.0 -O2 -Wl,-no_warn_duplicate_libraries" CGO_ENABLED=1 go build -trimpath -ldflags="$(LDFLAGS)" -tags $(call tags,$(TAGS) $(MACOS_ADD_TAGS)) -buildmode=c-shared -o $(BINDIR)/$(LIBNAME)-arm64.dylib ./platform/desktop

macos-tunnel:
	mkdir -p $(BINDIR)
	$(FFI_BUILD) --platform macos

macos: prepare macos-amd64 macos-arm64 macos-tunnel
	lipo -create $(BINDIR)/$(LIBNAME)-amd64.dylib $(BINDIR)/$(LIBNAME)-arm64.dylib -output $(BINDIR)/$(LIBNAME).dylib
	cp $(BINDIR)/$(LIBNAME).dylib ./$(LIBNAME).dylib
	mv $(BINDIR)/$(LIBNAME)-arm64.h $(BINDIR)/desktop.h
	test -d $(BINDIR)/HiddifyTunnelCore

macos-lite: prepare
	mkdir -p $(BINDIR)
	@arch=$$(uname -m); \
	if [ "$$arch" = "arm64" ]; then \
		$(MAKE) macos-arm64; \
		cp $(BINDIR)/$(LIBNAME)-arm64.dylib $(BINDIR)/$(LIBNAME).dylib; \
		mv $(BINDIR)/$(LIBNAME)-arm64.h $(BINDIR)/desktop.h; \
	elif [ "$$arch" = "x86_64" ]; then \
		$(MAKE) macos-amd64; \
		cp $(BINDIR)/$(LIBNAME)-amd64.dylib $(BINDIR)/$(LIBNAME).dylib; \
		mv $(BINDIR)/$(LIBNAME)-arm64.h $(BINDIR)/desktop.h 2>/dev/null || mv $(BINDIR)/$(LIBNAME)-amd64.h $(BINDIR)/desktop.h; \
	else \
		echo "unsupported macOS arch: $$arch" >&2; exit 1; \
	fi
	cp $(BINDIR)/$(LIBNAME).dylib ./$(LIBNAME).dylib

prepare:
	go mod tidy

print-%:
	@echo '$($*)'

clean:
	rm -rf $(BINDIR)/*

release:
	@bash -c '.github/change_version.sh'
