---
status: open
topics: [docs, openapi, redoc]
---
# 2026-12-23 — API-референс на инструментах owo вместо Redoc

Реализовать API-референс (аналог Redoc) средствами собственных инструментов owo — предположительно, через наши инструменты это будет сложно. Отдельно проверить такую возможность; если её нет — посмотреть возможность встроить генерацию Redoc в сайт либо рассмотреть альтернативные инструменты. Это мысли на будущее, без решения о замене. Сейчас API-страница документации owo — Redoc, встроенный в VitePress: локальный `docs/public/redoc.standalone.js` (офлайн) читает `docs/public/openapi.json`, страница в `docs/api/`, спека генерируется из swag-аннотаций в Go скриптом `scripts/generate-openapi.sh` и проверяется `internal/server/openapi_contract_test.go`; Redoc выбран владельцем (отклонённые альтернативы: Swagger UI, Scalar, Stoplight Elements), подробности — `journal/plans/2026-12-21_documentation.md`, связанные заметки — `journal/backlog/2026-12-15_owo-docs-publishing.md`, `journal/backlog/2026-12-15_swagger-api-docs.md`.
