#!/usr/bin/env bash
# 构建单二进制并剥离符号表与 DWARF 调试信息（-s -w），同时去除本地路径（-trimpath）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

mkdir -p dist
LDFLAGS="-s -w"

CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" -o dist/channelgo.new ./cmd/channelgo
mv -f dist/channelgo.new dist/channelgo

ls -lh dist/channelgo
