#!/bin/sh
# Runs the built owo services from tmp/bin until stopped (used by Air and dev.sh).
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BIN_DIR="${OWO_BIN_DIR:-$ROOT/tmp/bin}"
CORE_LISTEN_ADDR="${CORE_LISTEN_ADDR:-127.0.0.1:9001}"
RENDERER_LISTEN_ADDR="${RENDERER_LISTEN_ADDR:-127.0.0.1:9002}"
CORE_ADDR="${CORE_ADDR:-$CORE_LISTEN_ADDR}"
RENDERER_ADDR="${RENDERER_ADDR:-$RENDERER_LISTEN_ADDR}"
export CORE_LISTEN_ADDR RENDERER_LISTEN_ADDR CORE_ADDR RENDERER_ADDR

for bin in core renderer gateway worker; do
    if [ ! -x "$BIN_DIR/$bin" ]; then
        echo "missing $BIN_DIR/$bin (build first)" >&2
        exit 1
    fi
done

pids=
start() {
    "$@" &
    pids="$pids $!"
}

stop() {
    trap - TERM INT
    for pid in $pids; do
        kill -TERM "$pid" 2>/dev/null || true
    done
    wait 2>/dev/null || true
    exit 0
}
trap stop TERM INT

start "$BIN_DIR/core"
start "$BIN_DIR/renderer"
start "$BIN_DIR/gateway"
start "$BIN_DIR/worker"

wait
