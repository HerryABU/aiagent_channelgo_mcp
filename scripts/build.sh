#!/usr/bin/env bash
# 构建单二进制并剥离符号表与 DWARF 调试信息（-s -w），同时去除本地路径（-trimpath）。
# Windows（Git Bash / MSYS / Cygwin）产物为 dist/channelgo.exe，其余平台为 dist/channelgo。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

mkdir -p dist
LDFLAGS="-s -w"

# Vue 3 CSR 前端先构建到 internal/api/web/dist，随后由 go:embed 打入单二进制。
(cd web && npm ci --no-audit --no-fund && npm run build)

BIN="dist/channelgo"
case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN* | Windows*) BIN="dist/channelgo.exe" ;;
esac

# 先写临时名再换名：Windows 上直接覆盖正在运行的 exe 会因文件占用失败。
CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" -o "$BIN.new" ./cmd/channelgo
mv -f "$BIN.new" "$BIN"

printf '产物: %s\n版本: %s\n' "$BIN" "$("$BIN" --version)"
ls -lh "$BIN"
