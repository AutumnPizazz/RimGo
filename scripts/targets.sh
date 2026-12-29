#!/usr/bin/env bash
# 构建、检查与分发验收共用同一份目标列表。
# 此数组由 source 本文件的脚本使用。
# shellcheck disable=SC2034
RIMGO_TARGETS=(linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64)

rimgo_artifact_name() {
  local target="$1"
  printf 'rimgo-%s' "${target/\//-}"
  if [[ "$target" == windows/* ]]; then
    printf '.exe'
  fi
}
