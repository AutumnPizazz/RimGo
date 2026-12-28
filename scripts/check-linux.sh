#!/usr/bin/env bash
# 运行全部检查：格式、vet、测试与三平台交叉编译。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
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
go test ./...
echo "== 交叉编译 =="
GOOS=windows go build ./...
GOOS=darwin go build ./...
echo "全部检查通过"
