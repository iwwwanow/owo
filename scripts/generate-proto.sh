#!/usr/bin/env bash
# Regenerate internal/packages/contracts protobuf and gRPC code (pinned protoc and plugins).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PROTOC_VERSION="37.0"
PROTOC_GEN_GO_VERSION="v1.36.11"
PROTOC_GEN_GO_GRPC_VERSION="v1.6.1"

actual_protoc="$(protoc --version)"
if [ "$actual_protoc" != "libprotoc ${PROTOC_VERSION}" ]; then
	echo "protoc version must be libprotoc ${PROTOC_VERSION}, got: ${actual_protoc}" >&2
	exit 1
fi

TMP_BIN="$(mktemp -d)"
trap 'rm -rf "$TMP_BIN"' EXIT

GOBIN="$TMP_BIN" go install "google.golang.org/protobuf/cmd/protoc-gen-go@${PROTOC_GEN_GO_VERSION}"
GOBIN="$TMP_BIN" go install "google.golang.org/grpc/cmd/protoc-gen-go-grpc@${PROTOC_GEN_GO_GRPC_VERSION}"
export PATH="${TMP_BIN}:${PATH}"

mkdir -p internal/packages/contracts
rm -f internal/packages/contracts/*.pb.go

protoc \
	--proto_path=proto \
	--go_out=. \
	--go_opt=module=github.com/iwwwanow/owo \
	--go-grpc_out=. \
	--go-grpc_opt=module=github.com/iwwwanow/owo \
	proto/owo/v1/*.proto
