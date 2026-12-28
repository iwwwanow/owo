#!/bin/sh
# Builds all owo services and runs them locally.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export PUBLIC_DIR="${PUBLIC_DIR:-$ROOT/test/uploads}"
export STATIC_DIR="${STATIC_DIR:-$ROOT/web/static}"
export CACHE_DIR="${CACHE_DIR:-$ROOT/tmp/cache}"
export WORKER_DB_PATH="${WORKER_DB_PATH:-$ROOT/tmp/owo.data/worker.db}"
export TEMPLATES_DIR="${TEMPLATES_DIR:-$ROOT/web/templates}"
export PORT="${PORT:-3000}"
export CORE_LISTEN_ADDR="${CORE_LISTEN_ADDR:-127.0.0.1:9001}"
export RENDERER_LISTEN_ADDR="${RENDERER_LISTEN_ADDR:-127.0.0.1:9002}"
export CORE_ADDR="${CORE_ADDR:-$CORE_LISTEN_ADDR}"
export RENDERER_ADDR="${RENDERER_ADDR:-$RENDERER_LISTEN_ADDR}"

mkdir -p "$ROOT/tmp/bin" "$CACHE_DIR" "$ROOT/tmp/owo.data"
go build -o "$ROOT/tmp/bin/" ./cmd/core ./cmd/gateway ./cmd/renderer ./cmd/worker ./cmd/cli
exec "$ROOT/scripts/dev-run.sh"
