---
status: open
topics: [server, modules, scope, events, outbox]
---
# 2026-12-29 — область действия модуля и синхронность/события

Согласовано 2026-12-29: модуль Lua размещается в `.meta` целевой директории (`.../target-dir/.meta/index.lua`) и по умолчанию действует в рамках текущей директории (`target-dir`); влияние на дочерние директории задаётся явным флагом в конфиге. API-роут пишет в свою БД синхронно, а исходящие события отправляются асинхронно через outbox. Каталог событий v1 решается ближе к делу в пункте 14 по use cases; в прелюде только синтаксис/уникальность имён `events` и `type: server`.

Открыто: payload, ретраи/идемпотентность/таблицы outbox, внешние вебхуки, конкретный флаг влияния на дочерние директории.

Ссылки: `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`, `journal/backlog/2026-12-24_server-modules-runtime.md`, `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`, `journal/backlog/2026-12-28_core-events-outbox-open-question.md`.

## Обновление 2026-12-29

- Уточнение к частичному развёртыванию: `core` обязателен в любом инстансе; частичный набор сервисов допустим только с `core`, неполный gateway/renderer без core невозможен.
