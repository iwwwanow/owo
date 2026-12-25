---
status: open
topics: [architecture, extensions, planning, scripts, modules, platform]
---
# 2026-12-24 — что входит в «продуктовую архитектуру расширений» (без кода)

Тип: мысль; разобрать отдельно до реализации расширений.

Это не отдельная фича и не написание кода, а предварительное проектное решение: договориться о единой модели расширений owo, чтобы native/community-скрипты, серверные модули, платформа `owo.domain`, доставка через git и админка не изобретали каждый свои форматы и не смешивали зоны ответственности. Предлагается зафиксировать в письменном виде (заметка/решение/план) ответы на вопросы:

- термины и границы: клиентские/библиотечные скрипты, серверные модули/рантайм, prerender, native vs community; где проходит граница с ядром и админкой;
- единица расширения: файл/папка/URL/репозиторий, манифест и конфиг, точки входа, параметры, версии, включение per directory/page/instance;
- доставка и источник правды: uploads, репозиторий owo, git-репозитории, внешние URL; как это сочетается с `.meta`;
- жизненный цикл и исполнение: клиентская загрузка (`import()`), серверный запрос, prerender, hooks; какие API/данные/ручки доступны расширению;
- данные и состояние: write-API/CRUD, схемы/миграции, хранилище (например, SQLite на инстанс/песочницу — открытая идея), бэкапы;
- безопасность и лимиты: permissions, sandbox, память/CPU/время/диск, trust-политика community, обновления/supply-chain;
- события/вебхуки/lifecycle, наблюдаемость и диагностика, версионирование API расширений;
- как это связано с `owo.domain`: один мультитенантный процесс или отдельный инстанс/контейнер; квоты и изоляция.

Это исследование предложено делать первым (до серверных модулей и native/community-скриптов), потому что перечисленные фичи используют общий контракт; без него их придётся переделывать и размывать ответственность core/admin/platform. Работа не блокирует мелкие независимые задачи вроде git-интеграции данных в uploads и не является пунктом мастер-плана до согласования; результат — согласованный список решений и открытых вопросов, код не пишется. Связанные заметки: `journal/backlog/2026-12-24_server-modules-runtime.md`, `journal/backlog/2026-12-24_script-library-native-and-community.md`, `journal/backlog/2026-12-24_extension-security-and-limits.md`, `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`, `journal/backlog/2026-12-24_extension-api-versioning.md`, `journal/backlog/2026-12-24_owo-domain-variants.md`, `journal/backlog/2026-12-24_admin-independent-core-contract.md`, `journal/backlog/2026-12-24_script-registry-and-catalog.md`.

## Решение 2026-12-24 — утверждённые моменты

Утверждённые решения вынесены в `docs/architecture/extensions.md` и `docs/architecture/server-modules.md`; на них ссылаются `AGENTS.md` и связанные заметки. Зафиксированы: границы core/admin/`owo.domain`; виды расширений (client, Lua server, зарезервированный prerender); пути-директории с точкой входа `index.js`/`index.lua`; маркер `OWO` в комментарии в шапке; строгий sidecar-манифест `config.yaml` рядом с точкой входа (name, description, type, version, apiVersion, permissions, params, events; отдельного extension id нет — идентичность задаёт путь), маршруты server-модуля — inline в Lua через `owo.route{...}`; имена событий — точечные идентификаторы из версионированного каталога, `events` в манифесте проверяются хостом как разрешение; native — из `extensions/` того же публичного репозитория `iwwwanow/owo` с пиннингом по тегу (реестр native), community — из внешнего реестра, в инстансе хранится установленная копия с пиннингом и хэшем; local/community по умолчанию в песочнице, доверие — флагом владельца в `somedir/config.yaml` (установка/обновление не перезаписывает конфиг, trust из скачанного архива игнорируется); директории расширений остаются видимыми в контенте; YAML — единый формат конфигурации и метаданных; per-page клиентские скрипты остаются в `.meta/index.js` с импортами по абсолютным путям; данные расширений — в `data/` рядом с uploads/cache, неймспейс по пути директории модуля (без id), шифруются на диске; бэкап инстанса покрывает весь каталог инстанса (uploads, data и остальные данные, кроме cache); требования к `owo.domain` — изоляция корней и квоты.

Открытые вопросы для дальнейшего обсуждения: версия/`@timestamp` и защита копии от подмены (`journal/backlog/2026-12-24_extension-versioning-and-timestamp.md`), механизм шифрования данных и хранение ключей, приватные файлы и скрытие (`journal/backlog/2026-12-24_private-files-and-hiding.md`), политика доступа `?static` (`journal/backlog/2026-12-24_raw-static-access-policy.md`), API-совместимость, права/лимиты/песочница, события/вебхуки, вариант площадки `owo.domain`, а также очередь/сканер uploads (`journal/backlog/2026-12-24_fs-scanner-and-queue-service.md`).

## Обновление 2026-12-25 (продолжение)

- Целевая раскладка инстанса: namespaced-группы `owo.<group>` и `<instance>.<group>` (`owo.cache`, `owo.keys`, `owo.data`, `owo.extensions`, `owo.logs`; `iwwwanow.uploads`, `iwwwanow.data`), данные модулей — `<instance>.data/<module-path>/`, worker DB — `owo.data/worker.db`; полный контракт — `docs/architecture/extensions.md#instance-layout`. Текущая установка (`./owo/{uploads,cache,authorized_keys,ssh_keys}`) ещё не мигрирована.
- Событие сканера — `resource.changed` с payload-полем `source: "git"` (согласовано вместо `git_resource_changed`); события/outbox — зона core, не api.
- Границы сервисов: `core`, `gateway`, `renderer`, `worker`; `domain` — общий Go-пакет; gRPC-контракты, реестр фич (с тестами), OpenAPI-разделение (core — модули, gateway — свой API) — `docs/architecture/services.md`; кандидаты развёртывания и открытые вопросы — `journal/backlog/2026-12-25_worker-service-boundaries.md`, `journal/backlog/2026-12-25_deployment-models-services-and-containers.md`; состав бэкапа по группам и консистентная копия БД открыты.
