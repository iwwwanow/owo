---
layout: page
title: API reference
outline: false
---

# API reference

owo exposes a small HTTP API alongside the rendered website. The static gateway contract is an OpenAPI 3.1 document generated from declarative Go descriptions by `scripts/generate-openapi.sh` (`internal/packages/openapi31`) into `docs/public/openapi.json` and embedded as `internal/packages/openapi31/gateway.json`. The live `GET /openapi.json` endpoint and `owo openapi` merge operations of active loaded server modules into that static document; disabled/unavailable modules are omitted. The reference below is rendered by Redoc from the local `openapi.json` — no CDN is required.

<ClientOnly>
  <RedocViewer />
</ClientOnly>
