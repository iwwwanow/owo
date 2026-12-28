---
status: open
topics: [architecture, go, internal, packages, config]
---

# 2026-12-28 — деление internal на apps и packages

Связанная заметка: `journal/backlog/2026-12-28_internal-app-pkg-structure.md` (идея, статус open; по завершении плана обновить ссылкой на план, итогом и `status: done`).
Отложено вне плана: `journal/backlog/2026-12-28_spec-first-http-go.md` — spec-first для HTTP отложен владельцем и в этот план не входит.

## Порядок работ

1. [ ] Создать ветку от свежего master и зафиксировать план — `git fetch origin`; приёмка — ветка создана, чужие незакоммиченные правки не затронуты.
2. [x] Перенести пакеты конкретных сервисов под единый каталог приложений — `go build ./...`; приёмка — сборка зелёная, импорты и относительные пути тестов обновлены.
3. [x] Перенести общие пакеты под единый каталог общих пакетов — `go build ./...`; приёмка — сборка зелёная, импорты и относительные пути тестов обновлены.
4. [x] Разделить конфиги: per-service — в точки сборки, общие примитивы — в общий пакет с прямыми тестами — `go test -race`; приёмка — тесты зелёные, покрытие 100% statement.
5. [x] Обновить контракты и перегенерировать код — команда генерации; приёмка — повторная генерация без diff.
6. [x] Обновить скрипты генерации и внешние ссылки на старые пути — `go vet ./...`; приёмка — старых ссылок нет в актуальных файлах, сборка зелёная.
7. [ ] Прогнать полный гейт — `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`; приёмка — зелёно, покрытие 100% statement.
8. [ ] Проверить границы импортов и неизменность публичных контрактов — `go list ./...`; приёмка — запрещённых импортов нет, контракты без изменений.
9. [ ] Обновить журнал по итогу — ссылка на план и итог в бэклоге, итоговая запись сессии; приёмка — журнал обновлён.
10. [ ] Merge в master и push — merge ветки без fast-forward в master и push; приёмка — CI зелёный, рабочее дерево чистое кроме чужих правок.

## Цель и приёмка

Разделить `internal/` на `internal/apps/...` (код конкретных сервисов) и `internal/packages/...` (общий код, переиспользуемый несколькими сервисами), разделить смешанный пакет конфигов, обновить контракты и все внешние ссылки на старые пути — без изменения поведения HTTP/API/CLI/gRPC и конфигов.

Приёмка:

- Текущая раскладка `go list ./...` показывает пакеты сервисов только под `internal/apps/...`, а общие пакеты — только под `internal/packages/...`; пакетов сервисов и общих пакетов напрямую в `internal/` не осталось.
- Точки сборки остаются в `cmd/<service>`; per-service конфиги (`CoreConfig`, `GatewayConfig`, `RendererConfig`, `WorkerConfig` и их загрузчики) живут в соответствующих `cmd/<service>` (`config.go`/`config_test.go`, `package main`), общие примитивы парсинга и фич — в `internal/packages/config`.
- Границы импортов соблюдены: `cmd/*`, `internal/apps/*` и `internal/packages/*` могут импортировать `internal/packages/*`; `internal/packages/*` не импортирует `internal/apps/*` и `cmd/*` в production-коде (тестовые импорты из `_test.go`, включая `internal/packages/serviceclient/integration_test.go`, допустимы); `internal/packages/config` может импортировать `internal/packages/domain`, но не `internal/apps`.
- `option go_package` в proto указывает на `github.com/iwwwanow/owo/internal/packages/contracts;contracts`, сгенерированные файлы лежат в новом месте, скрипты генерации proto и OpenAPI указывают на новые пути, повторная генерация не даёт diff.
- Ожидается, что `docs/public/openapi.json` не изменился; если diff появился — он разобран и объяснён до merge.
- Поведение HTTP/API/CLI/gRPC и конфигов не изменилось (env-имена, дефолты и ошибки старта прежние).
- `go vet ./...`, `go build ./...` зелёные; `go test -race -coverprofile=coverage.out ./...` с фильтрацией `.pb.go:` даёт `total: (statements) 100.0%`.
- После merge в `master` и push CI зелёный; две незакоммиченные пользовательские правки планов не включены в ветку/коммиты и не изменены.

## Контекст и ограничения

- Репозиторий кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD `a9c3c1a1`, `origin/master` совпадает. Go-модуль `github.com/iwwwanow/owo`.
- В рабочем дереве есть две незакоммиченные пользовательские правки `journal/plans/2026-04-01_homepage-pages.md` и `journal/plans/2026-05-11_frames-hover.md` (обновлённые статусы 2026-12-28) — их нельзя включать в ветку/коммиты, удалять или править. Поэтому в ветке коммитить только свои пути выборочно и перед каждым коммитом проверять `git status`.
- Недавно выполнена миграция сервисов: `core`/`gateway`/`renderer`/`worker`, gRPC, `domain`, реестр фич; пункт 13 мастер-плана (`journal/plans/2026-12-19.master.owo-backlog-implementation.md`) остаётся открытым из-за git-интеграции и в этом плане не трогается.
- Текущая раскладка пакетов (`go list ./...`): entrypoints `cmd/cli`, `cmd/core`, `cmd/gateway`, `cmd/renderer`, `cmd/worker`; сервисные пакеты `internal/core` (с подпакетами `internal/core/content`, `internal/core/site`, `internal/core/imagecache`, `internal/core/registry`), `internal/gateway`, `internal/renderer`, `internal/worker`; общие `internal/domain`, `internal/text`, `internal/contracts` (сгенерированные pb.go из `proto/owo/v1`), `internal/serviceclient`, а также `internal/config`.
- `internal/config` смешанный: `config.go` с per-service структурами/загрузчиками `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker` и общими парсерами, `features.go` с `OWO_DISABLED_FEATURES`, `FEATURE_LEASE_TTL`, `ParseFeatureLeaseTTL`, `ParseDisabledFeatures`, `DefaultFeatureLeaseTTL`; зависит только от `domain`; импортируется `cmd/*`, `internal/core/registry`, `internal/serviceclient/register.go`.
- `internal/config` содержит: per-service `CoreConfig`, `GatewayConfig`, `RendererConfig`, `WorkerConfig`; дефолты портов/путей/лимитов/адресов; `parsePort`, `parsePositiveInt`, `parsePositiveDuration`, `valueOrDefault`; разбор фич-флагов.
- `internal/serviceclient` — общий для gateway/renderer/worker (core его не импортирует), ~750 строк кода + тесты: gRPC-клиенты, конвертация proto↔domain, Registrar с heartbeat/lease.
- Пакеты сервисов (core/gateway/renderer/worker) находятся сейчас прямо в `internal/`, как и общие; `internal/apps` и `internal/packages` ещё не существуют.
- Внешние ссылки на пути `internal/...`: `CLAUDE.md` (строки с описанием пакетов), `docs/architecture/services.md` (раздел Code layout: `internal/domain`, `cmd/...`), `scripts/generate-proto.sh` (комментирует `internal/contracts`, создаёт/удаляет `internal/contracts/*.pb.go`), `scripts/generate-openapi.sh` (`-d ./cmd/gateway,./internal/gateway`), `proto/owo/v1/*.proto` (`option go_package = "github.com/iwwwanow/owo/internal/contracts;contracts"` в 5 файлах). В `.air.toml` `include_dir = ["cmd", "internal", "pkg", "web"]` — `internal` уже покрывает новые пути, менять не нужно.
- CI `.github/workflows/release.yml`: `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, фильтр `.pb.go:` и гейт `total: (statements) 100.0%`. `.github/workflows/docs.yml` запускает `./scripts/generate-openapi.sh` и проверяет `git diff --exit-code -- docs/public/openapi.json`.
- `protoc` на этой машине не установлен (docker есть); `scripts/generate-proto.sh` требует `protoc` версии `libprotoc 37.0` (текущие pb.go сгенерированы protoc-gen-go v1.36.11, protoc v7.37.0). Предпосылка фазы регенерации — обеспечить нужный `protoc` (установка или docker) до перегенерации; иначе высок риск большого случайного diff в pb.go только из-за версии инструмента.
- Координация: одна ветка от свежего `master`, имя ветки `refactor/internal-apps-packages`; завершение — merge `--no-ff` в `master` и push; если `master` ушёл вперёд — merge `origin/master`, не rebase; force push не использовать без отдельного одобрения. По завершении обновить `journal/backlog/2026-12-28_internal-app-pkg-structure.md` (ссылка на план, итог, `status: done`) и создать итоговый дневник/запись сессии по docs-layout.
- Это чистый перенос/разделение пакетов: публичные HTTP/API/CLI/gRPC-контракты и поведение конфигов не меняются, spec-first для gateway вне области (отложен владельцем, см. `journal/backlog/2026-12-28_spec-first-http-go.md`).

## Решения и обоснования

Все решения ниже согласованы владельцем в беседе 2026-12-28.

| Решение | Почему | Отклонённые варианты |
|---|---|---|
| Делить `internal/` на `internal/apps/...` (код конкретных сервисов) и `internal/packages/...` (общий код, переиспользуемый несколькими сервисами); всё остаётся под `internal/` (не публичный API модуля) | Явно видно, что принадлежит одному сервису, а что общее; сервисные пакеты при этом не становятся публичным API модуля | Имена `app`/`pkg` из документации Go — владелец выбрал `apps`/`packages`; вынос общих пакетов в публичный корень модуля |
| Точка сборки остаётся в `cmd/<service>` (composition root), а не переезжает в `apps` | `cmd/` — стандартное место entrypoint'ов и composition root; переезд в `apps` ничего не даёт, но ломает привычную раскладку и ссылки | Entry points внутри `internal/apps/<service>/cmd` |
| Маппинг: в `internal/apps` уходят `core` (с подпакетами `content`, `site`, `imagecache`, `registry`), `gateway`, `renderer`, `worker`; в `internal/packages` — `domain`, `text`, `contracts`, `serviceclient` | Соответствует критерию «конкретный сервис vs общий код»; `serviceclient` согласован владельцем как общий пакет в `internal/packages/serviceclient` | `serviceclient` в `apps` (он общий для gateway/renderer/worker, core его не импортирует) |
| `config`: вариант 1 — per-service конфиги (структуры, `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker`, сервис-специфичные дефолты и их тесты) переезжают в `cmd/<service>` (файлы `config.go`/`config_test.go` в `package main`); общие примитивы (парсинг env `ParsePort(raw, fallback)`/`ParsePositiveInt`/`ParsePositiveDuration`/`ValueOrDefault`, разбор `OWO_DISABLED_FEATURES` и `FEATURE_LEASE_TTL`, `ParseFeatureLeaseTTL`/`ParseDisabledFeatures`, `DefaultFeatureLeaseTTL`, общие адреса сервисов по умолчанию `DefaultCoreAddr`/`DefaultRendererAddr`/`DefaultRendererListenAddr`) — в `internal/packages/config`. `DefaultPort` и остальные сервис-специфичные дефолты остаются в `cmd/<service>`, `ParsePort` получает fallback параметром. Пакет `packages/config` может импортировать `domain`, но не `apps`. Зависимости: `cmd/*` и `apps/*` и `packages/*` могут импортировать `packages/*`; `packages/*` не импортируют `apps/*` и `cmd/*` в production-коде (тестовые импорты из `_test.go` допустимы и проверяются отдельно) | Точка сборки — естественное место per-service конфига: он знает только свой сервис; общий пакет конфигов перестаёт знать про все сервисы сразу и не тащит per-service структуры в общие импорты (`internal/core/registry`, `internal/serviceclient/register.go` импортируют только общие примитивы) | (2) весь `config` оставить в `packages/config` со знанием про все сервисы; (3) гибрид с `apps/<service>/config.go` |
| Контракты: обновить `option go_package` в `proto/owo/v1/*.proto` на `github.com/iwwwanow/owo/internal/packages/contracts;contracts`, обновить `scripts/generate-proto.sh` и перегенерировать pb.go; обновить `scripts/generate-openapi.sh` на `./internal/apps/gateway`; `docs/public/openapi.json` ожидаемо не меняется (проверить, при диффе разобраться) | Сгенерированный код едет за новым местом пакетов; proto — источник истины пути генерации, скрипты должны совпадать с ним; OpenAPI-контракт при чистом переносе меняться не должен | Оставить `go_package` старым и полагаться на ручной перенос pb.go без перегенерации; править pb.go вручную |
| Поведение HTTP/API/CLI/gRPC и конфигов не меняется — чистый перенос/разделение пакетов; 100% покрытие Go сохраняется | Цель — структура пакетов, а не функциональные изменения; гейт 100% в CI не ослабляется | Попутные рефакторинги поведения в этом же заходе |
| Spec-first для gateway отложен владельцем и в план не входит | Отдельное отложенное решение, зафиксированное в `journal/backlog/2026-12-28_spec-first-http-go.md`; смешивание с переносом пакетов размывает приёмку | Включать spec-first в этот план |

## Фазы

### 1. Ветка и план

- Шаги: `git fetch origin`; создать ветку `refactor/internal-apps-packages` от свежего `master` (если `origin/master` ушёл вперёд — влить merge, не rebase); зафиксировать этот план в ветке; если выполнение идёт через `start-plan`, создать `journal/runs/<дата>_internal-apps-packages.md` со `status: running` и вести его; перед работой убедиться, что две незакоммиченные правки планов не попали в коммиты (коммитить только свои пути).
- Проверка/приёмка: `git status` показывает ветку и только чужие незакоммиченные правки вне коммитов; `git merge-base --is-ancestor origin/master HEAD` (с учётом возможного merge свежего master).
- Откат: удалить локальную ветку до push.

### 2. Перенос в `internal/apps`

- Шаги: перенести `internal/core` (с `content`, `site`, `imagecache`, `registry`), `internal/gateway`, `internal/renderer`, `internal/worker` в `internal/apps/core`, `internal/apps/gateway`, `internal/apps/renderer`, `internal/apps/worker` (предпочтительно `git mv` ради истории); обновить импорты по всему репозиторию (`cmd/*`, тесты, остальные пакеты). Обновить относительные пути тестов, которые ломаются при углублении на один уровень: `internal/apps/renderer/renderer_test.go` и `internal/apps/gateway/helpers_test.go` (`filepath.Join("..", "..", "..", "web", "templates")`), `internal/apps/gateway/openapi_contract_test.go` (`filepath.Join("..", "..", "..", "docs", "public", "openapi.json")`); перед переносом найти все такие места `rg 'filepath.Join\("\.\."' internal --glob '*_test.go'`.
- Проверка/приёмка: `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` с фильтром `.pb.go:` — `total: (statements) 100.0%`.
- Откат: revert коммита фазы.

### 3. Перенос в `internal/packages`

- Шаги: перенести `internal/domain`, `internal/text`, `internal/serviceclient` в `internal/packages/domain`, `internal/packages/text`, `internal/packages/serviceclient`; обновить импорты. `contracts` и `config` на этом шаге не трогать (контракты — фаза 5, config — фаза 4). В `internal/packages/serviceclient/integration_test.go` обновить относительный путь к шаблонам (`filepath.Join("..", "..", "..", "web", "templates")`). Учесть, что `integration_test.go` — `package serviceclient_test` и импортирует `internal/apps/core` и `internal/apps/renderer`; это тестовый (`_test.go`) импорт, не production-зависимость `packages → apps`.
- Проверка/приёмка: полный гейт (`go vet`, `go build`, `go test -race` с покрытием 100%) зелёный.
- Откат: revert коммита фазы.

### 4. Разделение `config`

- Шаги: per-service части `internal/config` (`CoreConfig`/`GatewayConfig`/`RendererConfig`/`WorkerConfig`, `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker`, сервис-специфичные дефолты, включая `DefaultPort`, и их тесты) перенести в `cmd/core`, `cmd/gateway`, `cmd/renderer`, `cmd/worker` как `config.go`/`config_test.go` в `package main`; общие примитивы (`ParsePort(raw, fallback)`, `ParsePositiveInt`, `ParsePositiveDuration`, `ValueOrDefault`, разбор `OWO_DISABLED_FEATURES` и `FEATURE_LEASE_TTL` — `ParseDisabledFeatures`, `ParseFeatureLeaseTTL`, `DefaultFeatureLeaseTTL`, общие адреса по умолчанию `DefaultCoreAddr`/`DefaultRendererAddr`/`DefaultRendererListenAddr` и их тесты) перенести в `internal/packages/config`; переключить на новые пакеты `cmd/*/main.go` и `cmd/*/main_test.go` (в main-тестах используются `DefaultCoreAddr`/`DefaultRendererListenAddr`), `internal/apps/core/registry/registry.go` и `registry_test.go`, `internal/packages/serviceclient/register.go`; удалить старый `internal/config`. Поведение (env-имена, дефолты, ошибки) не менять. Добавить в `internal/packages/config` прямые unit-тесты на все ветки экспортированных `ParsePort`, `ParsePositiveInt`, `ParsePositiveDuration`, `ValueOrDefault` (пустое значение/дефолт, валидное, ошибка): сейчас они покрыты только косвенно через `Load*`, а после переноса `Load*`-тестов в `cmd/*` отдельного покрытия не будет.
- Проверка/приёмка: полный гейт зелёный, покрытие 100% statement по каждому пакету, включая `internal/packages/config` и перенесённые тесты конфигов в `cmd/*`; `internal/packages/config` импортирует только `internal/packages/domain` из внутренних пакетов и не импортирует `internal/apps`/`cmd`.
- Откат: revert коммита фазы.

### 5. Контракты: proto и генерация

- Шаги: предпосылка — обеспечить `protoc` версии `libprotoc 37.0`, которую требует `scripts/generate-proto.sh` (на машине `protoc` не установлен; текущие pb.go сгенерированы protoc-gen-go v1.36.11, protoc v7.37.0 — версию не понижать молча). Конкретный способ: скачать официальный `https://github.com/protocolbuffers/protobuf/releases/download/v37.0/protoc-37.0-linux-x86_64.zip` во временный каталог, распаковать целиком (`bin/` и `include/` рядом, так как `protoc` ищет well-known `google/protobuf/*.proto` из `include/`), проверить `protoc --version` == `libprotoc 37.0`, добавить `bin` в `PATH` и запустить `./scripts/generate-proto.sh` (не запускать в контейнере от root, чтобы не создавать root-owned `*.pb.go`). Обновить `option go_package` во всех 5 файлах `proto/owo/v1/*.proto` на `github.com/iwwwanow/owo/internal/packages/contracts;contracts`; перенести `internal/contracts` в `internal/packages/contracts`; обновить `scripts/generate-proto.sh` (комментарии и пути создания/удаления `*.pb.go`) под новый каталог и перегенерировать pb.go; обновить `scripts/generate-openapi.sh` на `-d ./cmd/gateway,./internal/apps/gateway`; обновить импорты сгенерированного пакета по репозиторию. Сгенерированные файлы вручную не править.
- Проверка/приёмка: старый каталог `internal/contracts` отсутствует (`test ! -d internal/contracts`), `./scripts/generate-proto.sh` повторно без diff; `./scripts/generate-openapi.sh` без нового diff в `docs/public/openapi.json` (если diff появился — разобраться и зафиксировать причину до merge); полный гейт зелёный, покрытие 100% с фильтром `.pb.go:`.
- Откат: revert коммита фазы (proto, скрипты и pb.go возвращаются согласованно одним коммитом).

### 6. Внешние ссылки и документация

- Шаги: обновить ссылки на старые пути `internal/...` в `CLAUDE.md` (строка 48 с `internal/gateway/openapi_contract_test.go`, строки 58–64 с описанием пакетов) и `docs/architecture/services.md` (раздел Code layout); финальным поиском `rg` по старым путям `internal/core`, `internal/gateway`, `internal/renderer`, `internal/worker`, `internal/domain`, `internal/text`, `internal/contracts`, `internal/serviceclient`, `internal/config` в актуальных файлах (`CLAUDE.md`, `docs/`, `scripts/`, `proto/`, `cmd/`, `.air.toml`, `go.mod`) убедиться, что ссылок не осталось. Исторические записи журнала (`journal/`, включая этот план и backlog-заметки) не переписываются и из поиска исключаются. `.air.toml` не трогать: `include_dir` уже содержит `internal`.
- Проверка/приёмка: поиск по старым путям в актуальных файлах пуст (журнал исключён); `go vet ./...`, `go build ./...` зелёные.
- Откат: revert коммита фазы.

### 7. Полный гейт и границы

- Шаги: прогнать полный гейт и проверки границ импортов через `go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./...` (production-импорты; `TestImports`/`XTestImports` не считаются нарушением, интеграционный тест `serviceclient_test` в `internal/packages/serviceclient` импортирует `internal/apps/*` допустимо).
- Проверка/приёмка: `go vet ./...`; `go build ./...`; `go test -race -coverprofile=coverage.out ./...` с фильтром `.pb.go:` — `total: (statements) 100.0%`; повторная генерация proto и OpenAPI без diff; `internal/packages/*` не импортирует `internal/apps/*` и `cmd/*` в production-коде (`Imports`), `internal/packages/config` не импортирует `internal/apps/*`; публичные HTTP/API/CLI/gRPC-контракты и поведение конфигов без изменений (тесты зелёные как до переноса).
- Откат: revert коммита фазы; если гейт красный только из-за этой фазы — чинить в ней же, а не ослаблять гейт.

### 8. Журнал, merge, push, CI

- Шаги: создать итоговый дневник/запись сессии по docs-layout; обновить `journal/backlog/2026-12-28_internal-app-pkg-structure.md` (ссылка на этот план, итог, `status: done`); перевести этот план в `status: done`; если выполнение идёт через `start-plan`, закрыть `journal/runs/<дата>_internal-apps-packages.md` (`status: done`, результат и ссылки по `docs-layout.md`); закоммитить только свои пути; merge ветки в `master` с `--no-ff` и push (при неинтерактивном git может требоваться `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`); дождаться зелёного CI.
- Проверка/приёмка: `origin/master` актуален; план и backlog в `done`; рабочее дерево чистое кроме двух чужих незакоммиченных правок планов, которые не тронуты; CI зелёный.
- Откат: revert merge-коммита и push (force push не использовать).

## Риски и открытые вопросы

- Открытых вопросов, блокирующих выполнение, нет: все решения согласованы владельцем 2026-12-28 (см. «Решения и обоснования»).
- `protoc` на машине не установлен, а `scripts/generate-proto.sh` требует ровно `libprotoc 37.0`; перегенерация другой версией может дать большой случайный diff в pb.go. Смягчение: сначала обеспечить нужную версию (установка или docker), перегенерировать, проверить повторную генерацию без diff; pb.go не править вручную.
- Риск случайно закоммитить две чужие незакоммиченные правки (`journal/plans/2026-04-01_homepage-pages.md`, `journal/plans/2026-05-11_frames-hover.md`): смягчение — выборочный `git add` только своих путей и `git status` перед каждым коммитом.
- Риск циклических импортов при разделении `config`: `internal/packages/config` может зависеть только от `internal/packages/domain` (и stdlib); per-service загрузчики в `cmd/*` не должны попадать в общие пакеты. Если при переносе всплывёт импорт общего пакета в per-service тип — выносить примитив в `packages/config`, а не тянуть per-service обратно.
- Риск просадки покрытия ниже 100% при переносе тестов конфигов в `cmd/<service>` и `internal/packages/config`: смягчение — тесты переезжают вместе с кодом в той же фазе, гейт `total: (statements) 100.0%` не ослаблять.
- Риск неожиданного diff в `docs/public/openapi.json` после обновления `scripts/generate-openapi.sh` (`.github/workflows/docs.yml` проверяет `git diff --exit-code`): ожидаемо файл не меняется; при диффе остановиться и разобраться до merge, а не коммитить молча.
- Spec-first для gateway отложен владельцем отдельной заметкой (`journal/backlog/2026-12-28_spec-first-http-go.md`) и вне области этого плана; пункт 13 мастер-плана остаётся открытым из-за git-интеграции и этим планом не закрывается.

## Ревью 2026-12-28

Раунд 1: достоверность по репозиторию подтверждена; приняты блокеры про относительные пути тестов (`renderer_test.go`, `gateway/helpers_test.go`, `openapi_contract_test.go`, `serviceclient/integration_test.go`) и прямые тесты общих примитивов `packages/config` для 100% покрытия; уточнены сигнатура `ParsePort(raw, fallback)` и состав общих/сервис-специфичных дефолтов, граница `packages → apps` только для production-импортов (тестовый импорт `serviceclient_test` допустим), конкретный способ получения `protoc 37.0`, точный набор файлов поиска старых путей, обновление `cmd/*/main_test.go` и статус плана/run-запись. Отклонённых замечаний нет.
Раунд 2: блокеров раунда 1 подтверждены закрытыми по репозиторию; приняты уточнения про полную распаковку `protoc` архива вместе с `include/` и перенос создания/закрытия run-записи `start-plan` в фазы 1 и 8; запись о ревью обновлена. Вердикт: готов к исполнению.

Итог ревью: 2 раунда, блокеров нет; план готов к исполнению.
