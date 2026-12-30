# Hiddify Core (Official sing-box)

[简体中文](README.md) | English

A lightweight Go core wrapper for [duanyunlun/hiddify-app](https://github.com/duanyunlun/hiddify-app), built directly on **official upstream `sing-box`** without the `hiddify-sing-box` fork.

## Purpose

- **Official Upstream `sing-box` Wrapper**: Depends directly on `github.com/sagernet/sing-box`, exposing the gRPC / libbox control interface with compatibility for both Stable (`v1.14.x`) and Beta (`v1.15.x`).
- **Subscription Parsing & Config Generation**: Parses common proxy protocols and subscription links into standard `sing-box` configs (default `cn` blacklist, Quick Rules, and rule sets).
- **Concurrent Group Latency Testing**: Uses upstream `urltest` to expand selector/rule groups, test leaf nodes concurrently, and update optimal selections.
- **Dual-Channel Automated Releases**: GitHub Actions builds and publishes `core-stable` and `core-beta` archives with `core-manifest.json` for Windows x64, Linux x64, and Android.

## Core Release Channels

- Stable: [core-stable](https://github.com/duanyunlun/hiddify-core/releases/tag/core-stable)
- Beta: [core-beta](https://github.com/duanyunlun/hiddify-core/releases/tag/core-beta)

## Build & Test

```bash
TAGS=$(make -s print-TAGS)
go vet -tags "$TAGS" ./v2/...
go test -tags "$TAGS" -ldflags=-checklinkname=0 ./v2/...

# Build per platform
make linux-amd64
make windows-amd64
make android
```

## Related Repositories & License

- Companion Client: [duanyunlun/hiddify-app](https://github.com/duanyunlun/hiddify-app)
- Upstream: [hiddify/hiddify-core](https://github.com/hiddify/hiddify-core) · [SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- License: GPL-3.0
