#!/usr/bin/env bash
# 构建并验收分发目录；只运行本机架构的 -version，不启动应用或扫描游戏。
# 用法: scripts/check-release.sh [版本号]
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/targets.sh"
VERSION="${1:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}"
"$ROOT/scripts/build.sh" "$VERSION"
DIST="${RIMGO_DIST_DIR:-$ROOT/dist}"
DIST="$(cd "$DIST" && pwd)"

echo "== 校验和与分发文档 =="
(cd "$DIST" && sha256sum -c SHA256SUMS)
cmp "$ROOT/LICENSE" "$DIST/LICENSE"
cmp "$ROOT/README.md" "$DIST/README.md"
for document in "$ROOT"/docs/*.md; do
  cmp "$document" "$DIST/docs/$(basename "$document")"
done
expected_count=$((${#RIMGO_TARGETS[@]} + 2 + $(find "$ROOT/docs" -maxdepth 1 -name '*.md' -type f | wc -l)))
actual_count="$(wc -l < "$DIST/SHA256SUMS")"
if [ "$actual_count" -ne "$expected_count" ]; then
  echo "校验和清单条目数错误：$actual_count，预期 $expected_count" >&2
  exit 1
fi

echo "== 目标平台与版本元数据 =="
host="$(go env GOHOSTOS)/$(go env GOHOSTARCH)"
for target in "${RIMGO_TARGETS[@]}"; do
  file="$DIST/$(rimgo_artifact_name "$target")"
  metadata="$(go version -m "$file")"
  grep -Fq "GOOS=${target%/*}" <<< "$metadata"
  grep -Fq "GOARCH=${target#*/}" <<< "$metadata"
  grep -Fq 'CGO_ENABLED=0' <<< "$metadata"
  if [ "$target" = "$host" ]; then
    actual_version="$("$file" -version)"
    if [ "$actual_version" != "rimgo $VERSION" ]; then
      echo "版本号不符：$actual_version，预期 rimgo $VERSION" >&2
      exit 1
    fi
  fi
  echo "$target 通过"
done
echo "分发验收通过；Windows/macOS 实机项见 docs/08-release-checklist.md"
