#!/usr/bin/env bash
# Regenerate docs/public/openapi.json from swag annotations (pinned swag version).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

SWAG_VERSION="v1.16.6"
TMP_OUT="$(mktemp -d)"
trap 'rm -rf "$TMP_OUT"' EXIT

go run "github.com/swaggo/swag/cmd/swag@${SWAG_VERSION}" init \
	-g main.go \
	-d ./cmd/gateway,./internal/apps/gateway \
	--parseInternal \
	--outputTypes json \
	--output "$TMP_OUT" \
	--quiet

mv "$TMP_OUT/swagger.json" docs/public/openapi.json
