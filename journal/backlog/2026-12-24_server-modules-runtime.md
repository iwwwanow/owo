---
status: open
topics: [server, modules, sandbox, api, crud, data, admin, limits]
---
# 2026-12-24 — серверные модули и серверный рантайм

Тип: идея / недетализированная фича.

Нужны собственные серверные модули для выполнения серверной логики и запросов: кастомные роуты, взаимодействие с другими ручками owo, CRUD-методы и влияние на данные; они должны работать без админки (через файлы/конфиг/CLI/HTTP) и реализовываться до админки, чтобы проверить изоляцию реализации (мастер-план, пункт 14). В рамках фичи нужно решить слой данных и write-API: хранилище CRUD, схемы/миграции, бэкапы и восстановление; первая мысль — отдельный SQLite на каждый инстанс/песочницу, но это не согласовано и решается ближе к реализации. Рантайм выбран 2026-12-24 — Lua (`journal/backlog/2026-12-21_lua-sandbox-scripts.md`); JS-песочница (`journal/backlog/2026-12-20_js-server-scripts.md`) не выбрана, детали — отдельно; безопасность, лимиты ресурсов/памяти/хранилища — `journal/backlog/2026-12-24_extension-security-and-limits.md`, события — `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`. Не путать с prerender-«server scripts» из `journal/backlog/2026-10-10_ssr-prerender-meta-scripts.md` (там первый пункт — разделить фичу на две части); архитектурный разбор расширений — `journal/backlog/2026-12-24_extension-architecture-design-scope.md`; общая рамка независимости — `journal/backlog/2026-12-24_admin-independent-core-contract.md`.

Документация утверждённых решений: `docs/architecture/server-modules.md`, `docs/architecture/extensions.md`. Модуль — директория с `index.lua` в uploads, маршруты объявляются в коде через `owo.route{...}` и доступны относительно директории модуля; рядом `config.yaml` с манифестом, детальными конфигами модуля/расширений и trust-флагом (owner-controlled; установка/обновление не перезаписывает, trust из скачанного архива игнорируется); подписки на события — в манифесте и проверяются хостом. Данные модуля — в `data/` рядом с uploads/cache, неймспейс по пути директории модуля (без отдельного id), шифруются на диске, входят в бэкап инстанса.

## Обновление 2026-12-25

- Последовательность работы: use cases → код модулей → реализация в owo (согласовано 2026-12-25). До реализации нужен список use cases; минимум: стена граффити, публикация встречи с богиней цветов 2 для всех пользователей сети.
- Данные: отдельный файл SQLite на модуль в `<instance>.data/<module-path>/` (целевая раскладка — `docs/architecture/extensions.md#instance-layout`; например `iwwwanow.data/<module-path>/`; согласовано 2026-12-25); имя файла модуля и таблицы/схема/сервисные БД открыты (пока зафиксирован только `owo.data/worker.db`); ключи шифрования — `owo.keys/`, область ключа открыта.
- Lua-модули работают только через `owo.*` API; права/permissions на модуль; лимиты и сетевой allowlist в `config.yaml` — см. `journal/backlog/2026-12-24_extension-security-and-limits.md`.
- Секреты модулей — `.env.encrypted` идея: `journal/backlog/2026-12-25_secrets-env-encrypted.md`; диагностика/логи — `journal/backlog/2026-12-25_per-path-diagnostics-logs.md` (`owo.logs/`).
- Бэкап: контракт предполагает инстансные данные включая `<instance>.data/`, но текущий `/backup` архивирует только uploads; состав по группам и консистентная копия SQLite открыты (`journal/backlog/2026-12-25_worker-service-boundaries.md`).
- OpenAPI: проект переходит на 3.1, от Swagger 2.0 отказываемся; OpenAPI модулей (дескрипторы маршрутов/схемы из Lua-рантайма) — зона core, OpenAPI собственного HTTP API — зона gateway/api-сервиса; объединение/публикация общего `openapi.json`, момент генерации и динамическая генерация из Lua — открытые вопросы (см. `docs/architecture/server-modules.md`, `docs/architecture/services.md`).
- Cross-ref: `journal/backlog/2026-12-25_worker-service-boundaries.md` (границы api/renderer/worker).
