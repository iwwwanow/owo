---
status: open
topics: [services, dependencies, architecture, config]
---
# 2026-12-29 — зависимости сервисов (depends-on)

Владелец 2026-12-29 указал: без `core` не работает по сути ни один сервис; нужно добавить в конфиг/описание каждого зависимого сервиса параметр `depends-on` (или `needed`) по аналогии с docker compose, например `core`, и аналогично описать остальные связи сервисов, а не только feature `requires`. `core` — база; gateway/renderer/worker зависят от `core`; связи gateway↔renderer и опциональные/обязательные зависимости нужно описать явно.

Открыто: где хранить декларацию (конфиг сервиса, proto/registry, docker compose), формат (`depends-on` список, required/optional), проверка при старте и через feature registry, поведение при отсутствии зависимости (fail-closed), как это влияет на частичный набор сервисов.

Ссылки: `docs/architecture/services.md`, `journal/backlog/2026-12-29_master-mode-instances-and-k3s.md`, `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`.

## Обновление 2026-12-29

- Уточнение: gateway может работать как API и без renderer, поэтому `gateway` имеет обязательный `depends-on: core`, а зависимость от `renderer` выражается через feature `requires` (`renderer.pages`, `renderer.robots`, `renderer.sitemap`) как опциональная/fail-closed. `renderer` и `worker` — `depends-on: core`; у `core` зависимостей нет.
- Где и в каком формате хранить `depends-on` (конфиг/манифест/registry/compose) — детализировать ближе к реализации.
