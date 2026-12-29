---
status: done
topics: [planning, extensions, prelude, master-plan, backlog, diary]
---
# 2026-12-29 — планирование прелюда 13a (контракт расширений перед 14–16)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`; planning-сессия, код не менялся, ветка реализации не создавалась. Создан план `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`; в мастер-плане `journal/plans/2026-12-19.master.owo-backlog-implementation.md` добавлен пункт `13a` перед 14, к 14–16 добавлены пометки зависимости, позже детали разнесены в пункты 14 и 23 и добавлен пункт 25 для будущих задач. Планировочные docs закоммичены и запушены в `master` (`24ea168e`, `9b9f65f0` — включая отдельную заметку image-resize; финальные правки плана/дневника — отдельный docs-коммит).
- План прошёл 2 раунда ревью `plan-reviewer`; замечания обоих раундов приняты и внесены (без отклонённых); после сужения объёма 13a и переноса внешних вопросов в мастер-план повторное ревью не запускалось (лимит 2 раунда исчерпан ранее).
- Согласованные решения по 13a: flat-раскладка внутри контейнера `/var/www/owo/{uploads,data,keys,extensions,logs,cache,private}` (без `owo.`-префикса); хост-корень `~/.owo`, flat-имена `~/.owo/owo.<scope>` (master) и `~/.owo/<instance>.<scope>` (дочерние), монтирование в `/var/www/owo/<scope>`; миграции старой раскладки нет, новые инстансы с нуля; строгий манифест `config.yaml` + `OWO`-маркер + `apiVersion=1` + `scope: { children: false }` (bool, default false, только server); owner-конфиг не перезаписывается; ревизии в `extensions/`: схема A (`<sha256(sourceURL)>/<sha256(modulePath)>/<sha256(payload)>`, timestamp в метаданных), активная копия в `uploads/` копией, staging/backup в `.owo.tmp`, без квот в 13a; generic `KeyStore.EnsureKey(keyID)` с автогенерацией, права 0600/0700, ключи under `keys/`, без envelope/master-child API; зарезервированные фичи `core.extensions`/`gateway.extensions` активные, `core.server-modules`/`core.events`/`core.script-library`/`gateway.server-modules`/`admin.panel` reserved disabled; headless-контракт gRPC `ExtensionManager` + HTTP `/admin/extensions` (ADMIN_TOKEN) + CLI `owo extensions ...`; OpenAPI остаётся Swagger 2.0 в 13a, 3.1 в пункте 14.
- Вне 13a (перенесено в мастер-план): пункт 14 — `?static` политика, события/каталог v1/payload/outbox/ретраи/вебхуки, OpenAPI 3.1 + module OpenAPI, бэкапы `/backup` JSON-индекс + `/backup/{uploads,keys,data,private,extensions,logs}` + `/backup/all` + консистентный SQLite, worker-зеркалирование структуры + `.env`→`.env.encrypted` в private; пункт 23 — master-режим/k3s/`owo add instance`, квота 500 MiB per-instance в master-режиме (включая master, все пользовательские файлы кроме cache; константа/env; механика/k3s storage ближе к реализации), envelope-ключи/мастер-ключ 0600 без passphrase (критический риск), выдача ключа дочернему через API master; пункт 25 — `depends-on` сервисов, `private/tmp`/`public/tmp` + SDK, Dockerfile/другие бэкенды серверных модулей, `last_backup_at`/история бэкапов, разделение data-бэкапа system/uploads, распространение CLI `owo` на хост.
- Ключевые backlog-заметки 2026-12-29: `2026-12-29_master-mode-instances-and-k3s.md`, `_extension-revision-layout-and-limit.md`, `_instance-disk-quota-scope.md`, `_keys-and-secret-levels.md`, `_master-key-at-rest-critical-risk.md`, `_backup-endpoints-interfaces.md`, `_backup-history-and-last-backup.md`, `_backup-data-split-system-uploads.md`, `_private-directory-groups.md`, `_static-exposure-risk.md`, `_private-public-tmp-and-sdk.md`, `_install-modes-and-layout-reset.md`, `_module-scope-and-events-delivery.md`, `_openapi-31-transition-decision.md`, `_service-dependencies-depends-on.md`, `_lua-module-tmp-api.md`, `_server-modules-dockerfile-backends.md`.

## Проверки

- Код не менялся; `go vet`/тесты/сборка/OpenAPI-генерация не запускались (docs-only сессия). Проверены git status/логи, ревью плана 2 раунда, ссылки/файлы; коммиты/пуш выполнены.

## Подводные камни

- 13a легко разрастается master-режимом/k3s/бэкапами/квотами/ключами — их явно вынесли; строгий манифест требует заранее поле `scope.children`; лимиты 500 MiB действуют только в master-режиме; мастер-ключ 0600 без passphrase — критический риск на будущее; OpenAPI 3.1 не смешивать с прелюдом; `depends-on` и будущие tmp/Dockerfile-модули — отдельные задачи.

## Остаток

- Реализация 13a в чистой сессии через `start-plan`; после merge 13a создать worktree `feat/server-modules`, `feat/script-library`, `feat/admin-panel`; затем планы 14/15/16; открытые вопросы перенесены в пункты 14/23/25 мастер-плана; критический риск мастер-ключа остаётся open; `iwwwanow_infrastructure`/`iwwwanow_uiu` не трогались.
