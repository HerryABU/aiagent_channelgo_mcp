#!/usr/bin/env bash
# 校验各处版本号一致，避免只改一处导致产物版本与前端包版本打架。
# 覆盖：internal/config 默认 Version、configs/config.json、configs/config.example.json、web/package.json、web/package-lock.json。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

extract() { sed -n "$2" "$1" | head -1; }

GO_VER="$(extract internal/config/config.go 's/.*Version: "v\([0-9][0-9.]*\)".*/\1/p')"
CFG_VER="$(extract configs/config.json 's/.*"version": "v\?\([0-9][0-9.]*\)".*/\1/p')"
EX_VER="$(extract configs/config.example.json 's/.*"version": "v\?\([0-9][0-9.]*\)".*/\1/p')"
WEB_VER="$(extract web/package.json 's/.*"version": "\([0-9][0-9.]*\)".*/\1/p')"
LOCK_VER="$(extract web/package-lock.json 's/.*"version": "\([0-9][0-9.]*\)".*/\1/p')"

printf 'internal/config : %s\n' "${GO_VER:-<缺失>}"
printf 'configs/配置    : %s\n' "${CFG_VER:-<缺失>}"
printf 'configs 示例    : %s\n' "${EX_VER:-<缺失>}"
printf 'web/package     : %s\n' "${WEB_VER:-<缺失>}"
printf 'package-lock    : %s\n' "${LOCK_VER:-<缺失>}"

fail=0
for pair in "GO_VER:$GO_VER" "CFG_VER:$CFG_VER" "EX_VER:$EX_VER" "WEB_VER:$WEB_VER" "LOCK_VER:$LOCK_VER"; do
  name="${pair%%:*}"
  value="${pair#*:}"
  if [ -z "$value" ] || { [ -n "$GO_VER" ] && [ "$value" != "$GO_VER" ]; }; then
    printf '版本不一致: %s=%s，期望 %s\n' "$name" "$value" "$GO_VER" >&2
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  exit 1
fi
printf '版本一致: %s\n' "$GO_VER"
