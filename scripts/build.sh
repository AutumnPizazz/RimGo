#!/usr/bin/env bash
# 交叉编译 RimGo 的三平台产物到 dist/ 目录。
# 用法: scripts/build.sh [版本号]
set -euo pipefail

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
mkdir -p "$DIST"

# 默认纯 Go 构建（不依赖 cgo），便于交叉编译。
export CGO_ENABLED=0

build() {
  local goos="$1" goarch="$2" out="$3"
  echo "构建 $goos/$goarch -> dist/$out"
  GOOS="$goos" GOARCH="$goarch" go build \
    -trimpath \
    -ldflags "-s -w -X main.version=$VERSION" \
    -o "$DIST/$out" "$ROOT/cmd/rimgo"
}

build linux amd64 rimgo-linux-amd64
build linux arm64 rimgo-linux-arm64
build windows amd64 rimgo-windows-amd64.exe
build darwin amd64 rimgo-darwin-amd64
build darwin arm64 rimgo-darwin-arm64

# 生成校验和，便于分发时核对。
(cd "$DIST" && sha256sum rimgo-* > SHA256SUMS)
echo "完成，产物在 $DIST"
