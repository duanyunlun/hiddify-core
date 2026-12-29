#!/usr/bin/env bash
set -euo pipefail

# Ensure non-interactive shells load PATH / env exports from ~/.bashrc.
touch "$HOME/.bashrc"
sed -i '/case \$- in/,/esac/d' "$HOME/.bashrc" 2>/dev/null || true

if ! grep -qF '$HOME/.local/go/bin' "$HOME/.bashrc"; then
  echo 'export PATH="$HOME/.local/go/bin:$HOME/.local/bin:$PATH"' >> "$HOME/.bashrc"
fi
NDK_VER="28.2.13676358"
NDK_DIR="${ANDROID_HOME:-/opt/android-sdk}/ndk/${NDK_VER}"
NDK_LINE="export ANDROID_NDK_HOME=\"${NDK_DIR}\""
grep -qxF "$NDK_LINE" "$HOME/.bashrc" || echo "$NDK_LINE" >> "$HOME/.bashrc"

export PATH="$HOME/.local/go/bin:$HOME/.local/bin:$PATH"
export ANDROID_NDK_HOME="$NDK_DIR"

# Rewrite GitHub SSH URLs to HTTPS for submodule checkouts in token-authenticated VMs.
(git config --global --get-all url."https://github.com/".insteadOf 2>/dev/null || true) | grep -qxF "ssh://git@github.com/" \
  || git config --global --add url."https://github.com/".insteadOf "ssh://git@github.com/"
(git config --global --get-all url."https://github.com/".insteadOf 2>/dev/null || true) | grep -qxF "git@github.com:" \
  || git config --global --add url."https://github.com/".insteadOf "git@github.com:"

# Install missing Ubuntu system packages needed for builds and protobuf codegen.
APT_PKGS=(lld protobuf-compiler)
MISSING_PKGS=()
for pkg in "${APT_PKGS[@]}"; do
  if ! dpkg -s "$pkg" >/dev/null 2>&1; then
    MISSING_PKGS+=("$pkg")
  fi
done
if [ "${#MISSING_PKGS[@]}" -gt 0 ]; then
  DEBIAN_FRONTEND=noninteractive sudo apt-get update -y
  DEBIAN_FRONTEND=noninteractive sudo apt-get install -y --no-install-recommends "${MISSING_PKGS[@]}"
fi

# Install Go version required by go.mod into ~/.local/go if not already active.
GO_VER="$(awk '/^go / {print $2; exit}' go.mod)"
GO_VER="${GO_VER:-1.27.5}"
if [ "$(go version 2>/dev/null | awk '{print $3}')" != "go${GO_VER}" ]; then
  mkdir -p "$HOME/.local"
  tmp_tgz="$(mktemp)"
  trap 'rm -f "$tmp_tgz"' EXIT
  curl -fsSL --retry 3 "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" -o "$tmp_tgz"
  rm -rf "$HOME/.local/go"
  tar -C "$HOME/.local" -xzf "$tmp_tgz"
  rm -f "$tmp_tgz"
  trap - EXIT
fi

# Install Go protobuf plugins used by `make protos`.
command -v protoc-gen-go >/dev/null 2>&1 || go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2
command -v protoc-gen-go-grpc >/dev/null 2>&1 || go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
command -v protoc-gen-doc >/dev/null 2>&1 || go install github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc@latest

# Install Android NDK r28 for `make android` if sdkmanager is available.
if command -v sdkmanager >/dev/null 2>&1 && [ ! -d "$NDK_DIR" ]; then
  (yes || true) | sdkmanager --install "ndk;${NDK_VER}"
  (yes || true) | sdkmanager --licenses >/dev/null || true
fi

# Initialize nested submodules (hiddify-sing-box, replace/*, ray2sing) and warm Go module cache.
git submodule update --init --recursive --jobs 8
go mod download
