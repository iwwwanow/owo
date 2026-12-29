---
status: open
topics: [events, outbox, retention, limits]
---
# 2026-12-29 — retention outbox и лимит payload событий

В пункте 14 реализованы durable outbox `data/events.db` и каталог событий v1 (`resource.changed`, `resource.deleted`, `instance.started`), но таблицы `events`/`deliveries` растут неограниченно: `resource.changed` пишется на каждый путь git-сканера, старые доставленные/мёртвые строки не чистятся. `owo.events.emit` проверяет имя из каталога и JSON-объект, но не ограничивает размер payload.

Открыто: retention/compaction (TTL, лимит строк/размера, vacuum), лимит размера payload для `owo.events.emit` и внешних продюсеров, политика dead-letter истории; внешние вебхуки — отдельная заметка `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`. Связано: `docs/architecture/server-modules.md`, `journal/plans/2026-12-29_server-modules-runtime.md`, `journal/runs/2026-12-29_server-modules-runtime.md`.
