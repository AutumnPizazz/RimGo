#!/usr/bin/env bash
# 交叉编译 RimGo 的三平台产物，附带分发文档和校验和。
# 用法: scripts/build.sh [版本号]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/targets.sh"
VERSION="${1:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}"
if [[ ! "$VERSION" =~ ^[[:alnum:]][[:alnum:]._+-]*$ ]]; then
  echo "无效版本号：只允许字母、数字、点、下划线、加号和连字符" >&2
  exit 2
fi
DIST="${RIMGO_DIST_DIR:-$ROOT/dist}"
mkdir -p "$DIST"
DIST="$(cd "$DIST" && pwd)"
cd "$ROOT"

# 默认纯 Go 构建（不依赖 cgo），便于交叉编译。
export CGO_ENABLED=0

build() {
  local goos="$1" goarch="$2" out="$3"
  echo "构建 $goos/$goarch -> $DIST/$out"
  GOOS="$goos" GOARCH="$goarch" go build \
    -trimpath \
    -ldflags "-s -w -X main.version=$VERSION" \
    -o "$DIST/$out" "$ROOT/cmd/rimgo"
}

artifacts=()
for target in "${RIMGO_TARGETS[@]}"; do
  name="$(rimgo_artifact_name "$target")"
  build "${target%/*}" "${target#*/}" "$name"
  artifacts+=("$name")
done

# 许可证及使用说明必须随产物分发，保留完整条款和版权行。
cp "$ROOT/LICENSE" "$ROOT/README.md" "$DIST/"
mkdir -p "$DIST/docs"
documents=()
for document in "$ROOT"/docs/*.md; do
  cp "$document" "$DIST/docs/"
  documents+=("docs/$(basename "$document")")
done

# 生成校验和，便于分发时核对。
(cd "$DIST" && sha256sum "${artifacts[@]}" LICENSE README.md "${documents[@]}" > SHA256SUMS)
echo "完成，产物在 $DIST"
