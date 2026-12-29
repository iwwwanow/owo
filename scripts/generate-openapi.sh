#!/usr/bin/env bash
# Regenerate the OpenAPI 3.1 gateway specification from the declarative Go source.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

go run ./internal/packages/openapi31/cmd/openapi
