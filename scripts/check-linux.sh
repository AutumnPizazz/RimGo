#!/usr/bin/env bash
# Linux 上的统一检查入口，也可由 CI 直接调用。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
source "$ROOT/scripts/targets.sh"
echo "== shell 语法 =="
for script in scripts/*.sh; do
  bash -n "$script"
done
if command -v shellcheck >/dev/null 2>&1; then
  shellcheck scripts/*.sh
fi
if command -v node >/dev/null 2>&1; then
  echo "== JavaScript 语法 =="
  for script in internal/server/web/*.js; do
    node --check "$script"
  done
  for script in scripts/check-*.mjs; do
    node --check "$script"
  done
fi
echo "== gofmt =="
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "以下文件未格式化："
  echo "$unformatted"
  exit 1
fi
echo "== go vet =="
go vet ./...
echo "== go test =="
go test -count=1 ./...
echo "== go test -race =="
CGO_ENABLED=1 go test -race -count=1 ./...
echo "== 交叉编译 =="
for target in "${RIMGO_TARGETS[@]}"; do
  echo "构建检查 $target"
  CGO_ENABLED=0 GOOS="${target%/*}" GOARCH="${target#*/}" go build ./...
done
echo "全部检查通过"
