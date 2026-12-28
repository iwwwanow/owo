---
status: open
topics: [architecture, go, openapi, spec-first]
---
# 2026-12-28 — spec-first для HTTP-серверов

Тип: идея. Стоит ли перевести HTTP-слой на spec-first, когда контракт (OpenAPI) — источник истины до кода: gRPC уже proto-first (`proto/owo/v1`, `scripts/generate-proto.sh`), а HTTP-контракт code-first: `swag`-аннотации в Go → `scripts/generate-openapi.sh` → `docs/public/openapi.json`, контракт проверяется `internal/server/openapi_contract_test.go`. Возможный переход gateway к OpenAPI-first требует отдельного обсуждения и в переезд путей не входит; по `docs/architecture/services.md` gateway владеет OpenAPI своего HTTP API (static `swag` part), core владеет OpenAPI модулей, а публикация/слияние двух частей остаётся открытым вопросом (`journal/backlog/2026-12-24_server-modules-runtime.md`). Открыто: нужен ли spec-first для gateway и в каком объёме (только валидация и контрактные тесты или генерация серверного кода) и как это соотносится с OpenAPI модулей core, `swag`-аннотациями и `docs/public/openapi.json`. Решение не принято (не согласовано); заниматься вопросом владелец планирует после текущей итерации архитектуры — не сейчас. Связано с `journal/backlog/2026-12-28_internal-app-pkg-structure.md`.
