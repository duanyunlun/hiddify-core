# Hiddify Core (Official sing-box)

简体中文 | [English](README_en.md)

为 [duanyunlun/hiddify-app](https://github.com/duanyunlun/hiddify-app) 配套改造的轻量 Go 核心封装层，直接基于**官方上游 `sing-box`**，不再依赖 `hiddify-sing-box` 魔改分支。

## 仓库用处

- **官方上游 `sing-box` 封装**：直接依赖 `github.com/sagernet/sing-box`，提供 gRPC / libbox 控制接口，兼容 Stable (`v1.14.x`) 与 Beta (`v1.15.x`)。
- **订阅解析与标准配置生成**：解析主流代理协议与订阅链接，生成标准 `sing-box` 配置（默认 `cn` 黑名单、快捷规则、规则集）。
- **分组并发延迟测速**：基于官方 `urltest` 并发测速，自动展开选择器/规则分组并更新最优节点。
- **双通道自动发布**：GitHub Actions 自动构建 `core-stable` 与 `core-beta` 核心包及 `core-manifest.json`（Windows x64、Linux x64、Android）。

## 核心发布通道

- Stable：[core-stable](https://github.com/duanyunlun/hiddify-core/releases/tag/core-stable)
- Beta：[core-beta](https://github.com/duanyunlun/hiddify-core/releases/tag/core-beta)

## 构建与测试

```bash
TAGS=$(make -s print-TAGS)
go vet -tags "$TAGS" ./v2/...
go test -tags "$TAGS" -ldflags=-checklinkname=0 ./v2/...

# 按目标平台构建
make linux-amd64
make windows-amd64
make android
```

## 相关仓库与许可

- 配套客户端：[duanyunlun/hiddify-app](https://github.com/duanyunlun/hiddify-app)
- 上游项目：[hiddify/hiddify-core](https://github.com/hiddify/hiddify-core) · [SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- 许可证：GPL-3.0
