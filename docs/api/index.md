---
layout: page
title: API reference
outline: false
---

# API reference

owo exposes a small HTTP API alongside the rendered website. The OpenAPI document is generated from annotations in the Go source with `scripts/generate-openapi.sh` and served as [openapi.json](/owo/openapi.json). The reference below is rendered by Redoc from that local file — no CDN is required.

<ClientOnly>
  <RedocViewer />
</ClientOnly>
