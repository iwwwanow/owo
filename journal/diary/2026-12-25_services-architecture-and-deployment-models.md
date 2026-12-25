---
status: done
topics: [architecture, services, extensions, diary]
---
# 2026-12-25 — границы сервисов и модели развёртывания

## Что сделано

- Сессия 2026-12-25 — фиксация границ сервисов и моделей развёртывания owo без кода (репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD `4bf4fc84`; рабочее дерево с незакоммиченными docs/journal-правками, коммитов в сессии нет). Код, сборка и тесты не менялись/не запускались.
- Создан `docs/architecture/services.md` — границы сервисов и общий code layout.
- Обновлены `docs/architecture/extensions.md` (instance layout, ссылка на services, событие, бэкап, диагностика) и `docs/architecture/server-modules.md` (пути данных/логов/ключей, OpenAPI-разделение, ссылка на services).
- Созданы backlog-заметки: `journal/backlog/2026-12-25_service-bundle-compose-image.md`, `journal/backlog/2026-12-25_backup-core-streaming-keys.md`, `journal/backlog/2026-12-25_service-logs-single-container.md`, `journal/backlog/2026-12-25_deployment-models-services-and-containers.md`.
- Обновлены заметки: `journal/backlog/2026-12-25_worker-service-boundaries.md`, `2026-12-25_extension-versioned-install-dirs.md`, `2026-12-25_per-path-diagnostics-logs.md`, `2026-12-25_secrets-env-encrypted.md`, `2026-12-24_git-integration-options.md`, `2026-12-24_fs-scanner-and-queue-service.md`, `2026-12-24_events-webhooks-lifecycle.md`, `2026-12-24_server-modules-runtime.md`, `2026-12-24_extension-security-and-limits.md`, `2026-12-24_extension-architecture-design-scope.md`, `2026-12-24_owo-domain-variants.md`, `2026-12-24_observability-and-diagnostics.md`.
- Обновлён мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md`: пункты 13, 14, 15, 23, таблица решений (новая строка про сервисы и сетап 2026-12-25 и актуализация прежней строки).
- Предыдущие дневники `journal/diary/2026-12-25_extension-architecture-contract.md` и `journal/diary/2026-12-25_extension-open-questions-distribution.md` не редактировались.

## Решения и причины

- Сервисы: `core`, `gateway`, `renderer`, `worker`; `domain` — не сервис, а общий чистый Go-пакет сущностей/инвариантов без I/O, импортируемый любым сервисом. Код: `cmd/core`, `cmd/gateway`, `cmd/renderer`, `cmd/worker`; CLI — `cmd/cli/main.go`, собирается как бинарник `owo`; префиксы `owo-*` не используются. Внутренние контракты — gRPC, `domain` обычным пакетом.
- `gateway` — тонкий HTTP-фасад: публичный HTTP-контракт и свой OpenAPI (static swag), auth, маршрутизация/трансляция в gRPC core, без бизнес-логики/состояния/БД. OpenAPI модулей (дескрипторы/схемы маршрутов из Lua) — зона core; объединение/публикация общего `openapi.json` открыта.
- Направление зависимостей: `gateway`/`renderer`/`worker` могут вызывать `core`; `core` от них не зависит. Worker регистрируется в `core` (RegisterService + heartbeat/lease TTL + Unregister), пушит проекции/события, забирает команды из очереди; core-приложение читает реестр фич/проекции через порты, без per-request health-check в бизнес-логике; `domain` без I/O.
- Реестр фич: каждый сервис независим и опционален, публикует версионированный список фич (`id`, `contractVersion`, `requires`, active/inactive с причиной). Фича активна при включении конфигом и активных зависимостях; отсутствие зависимости отключает только зависимые фичи; fail-closed, без скрытой деградации (renderer не рендерит, gateway не отдаёт маршруты/данные). Реестр фич, гейтинг по зависимостям и поведение при отсутствии фичи должны быть покрыты тестами (требование владельца).
- Бэкап принадлежит `core`; gateway/api — только HTTP-ручка. Бэкап включает `owo.keys/` (иначе зашифрованные данные не восстановить), остаётся потоковым архивом без отдельного хранилища бэкапов. Текущий `/backup` пока архивирует только uploads; состав групп, консистентная копия SQLite, защита архива и restore открыты.
- Раскладка инстанса: namespaced-группы `owo.<group>` (`owo.cache`, `owo.keys`, `owo.data`, `owo.extensions`, `owo.logs`) и `<instance>.<group>` (`iwwwanow.uploads`, `iwwwanow.data`); данные worker — `owo.data/worker.db`; данные модуля — `<instance>.data/<module-path>/`; ключи — `owo.keys/`; логи — `owo.logs/`; ревизии установки — `owo.extensions/` (лимит 500 МБ); активная копия в `<instance>.uploads/`. Текущая установка `./owo/{uploads,cache,authorized_keys,ssh_keys}` не мигрирована.
- Событие сканера — `resource.changed` с payload-полем `source: "git"` (согласовано вместо `git_resource_changed`); события/каталог/outbox — зона `core`, не api.
- Схема сканера, оптимизации, интервалы/TTL и замеры — внутреннее дело worker, границы не блокируют.
- Worker подтверждён как отдельный опциональный `cmd/worker`/процесс/контейнер; gateway и renderer также опциональны.
- Фича образа с вложенным docker-compose — `journal/backlog/2026-12-25_service-bundle-compose-image.md`.
- Модели развёртывания сохранены как кандидаты до обсуждения ближе к платформе: A — один контейнер, процессы под супервизором, один cgroup, `ROOT_DIR=~/.owo/<instance>/`, без вложенного Docker; D — внешний контейнер `owo`/`owo-master` с вложенным Docker/Podman (DinD/rootless), внутренний `docker ps` показывает сервисы/инстансы. Желателен отдельный образ на сервис; совместимость с A и детали D открыты. Логи одного контейнера отложены (`journal/backlog/2026-12-25_service-logs-single-container.md`).

## Проверки

- Код, сборка и тесты не запускались; изменения только в docs/journal/мастер-плане.
- Проверка ссылок `journal/...`/`docs/...` в новых и обновлённых файлах скриптом: отсутствующих нет (кроме плейсхолдера `journal/plans/<file>.md` в мастер-плане).

## Подводные камни

- Есть противоречие/открытый вопрос упаковки: отдельные образы на сервис vs модель A требует комбинированного образа с процессами.
- Модель D требует вложенного привилегированного/rootless Docker/Podman, настройки портов/образов/логов/обновлений; для master лучше избегать третьего уровня вложенности (сервисы инстанса процессами).
- OpenAPI core (модули) и gateway (свой API) нужно будет объединять/публиковать — способ не решён.
- Реестр фич и контракт worker-core (heartbeat/lease, проекции, очередь, тесты) детально не специфицированы.
- `domain` не сервис; в обсуждении упоминался как сервис — не путать.
- Бэкап с ключами требует защиты архива и консистентной копии SQLite; текущий `/backup` покрывает только uploads.
- Логи в одном контейнере: единый stdout/stderr, нужен JSON с `service` или `owo.logs/`; отложено.
- Прочие открытые вопросы остаются в backlog-заметках (payload/синхронность событий, таблицы и БД, субдомены `owo.domain`, момент генерации OpenAPI, `?static`/приватные файлы, deprecation, песочница/лимиты, схема ревизий/timestamp, схема сканера/TTL после замеров).

## Остаток

- Следующая сессия: сначала перейти на утверждённый сетап сервисов (`docs/architecture/services.md`: `core`/`gateway`/`renderer`/`worker`, gRPC, `domain`-пакет, cmd-layout, реестр фич с тестами), затем приступить к реализации git-фичи (worker+сканер+git).
- Открытые темы позже: payload/синхронность событий и таблицы/БД; `owo.domain` субдомены; момент/объединение OpenAPI; `?static` и приватные файлы; deprecation; песочница/численные лимиты; схема ревизий/имя/timestamp; схема сканера/оптимизации/интервалы и TTL после замеров; детали бэкапа (состав, snapshot SQLite, защита архива, restore); механизм и протокол реестра фич; выбор модели развёртывания A/D и логи ближе к платформе.

```text
Продолжаем архитектуру расширений owo.

Контекст:
- Репо: /home/iwwwanow/Projects/iwwwanow_owo, ветка master
- Дневник: /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-25_services-architecture-and-deployment-models.md — там решения, подводные камни, остаток
- Связанные файлы: docs/architecture/services.md, journal/backlog/2026-12-25_worker-service-boundaries.md, journal/backlog/2026-12-25_deployment-models-services-and-containers.md
- Код, сборка и тесты не запускались; изменения только в docs/journal/мастер-плане

Сделано: зафиксированы границы сервисов core/gateway/renderer/worker, domain как общий Go-пакет, gRPC-контракты, реестр фич (с требованием тестов), OpenAPI-разделение, бэкап в core с ключами и потоковым архивом, namespaced-раскладка инстанса, событие resource.changed, модели развёртывания A/D (сохранены как кандидаты).
Остаток: переход на утверждённый сетап сервисов; затем реализация git; открытые вопросы из backlog-заметок.

Следующий шаг: начать с переезда на утверждённый сетап сервисов по docs/architecture/services.md — разделить internal/domain и cmd/core|gateway|renderer|worker|cli, ввести gRPC-контракты и реестр фич с тестами; после этого переходить к git/worker.
```
