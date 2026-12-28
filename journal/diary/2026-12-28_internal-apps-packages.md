---
status: done
topics: [architecture, go, internal, packages, config, session]
---
# 2026-12-28 — сессия: деление internal на apps и packages

## Что сделано

- Выполнен план `journal/plans/2026-12-28_internal-apps-packages.md` (`status: done`), фазы 2–8 (фаза 1 — ветка `refactor/internal-apps-packages` и план от `08031b38` — была выполнена заранее). Репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`; ветка влита в `master` через `merge --no-ff` (merge-коммит `81087077`) и запушена. Дневник и backlog добавлены финальным журнальным коммитом.
- Фаза 2 (`cd64bc98`): `internal/core` (с `content`, `site`, `imagecache`, `registry`), `internal/gateway`, `internal/renderer`, `internal/worker` перенесены `git mv` в `internal/apps/...`; импорты обновлены по репозиторию; относительные пути тестов к `web/templates` и `docs/public/openapi.json` углублены на один уровень.
- Фаза 3 (`ac99e17e`): `internal/domain`, `internal/text`, `internal/serviceclient` перенесены в `internal/packages/...`; путь к шаблонам в `serviceclient/integration_test.go` обновлён. Тестовый импорт `internal/apps/*` из `serviceclient_test` сохранён допустимым.
- Фаза 4 (`d6ce898e`): `internal/config` разделён. Per-service `CoreConfig`/`GatewayConfig`/`RendererConfig`/`WorkerConfig`, `Load*`, сервис-специфичные дефолты и тесты переехали в `cmd/<service>/config.go` и `config_test.go` (`package main`). Общие `ParsePort(raw, fallback)`, `ParsePositiveInt`, `ParsePositiveDuration`, `ValueOrDefault`, `DefaultCoreAddr`/`DefaultRendererAddr`/`DefaultRendererListenAddr`, разбор `OWO_DISABLED_FEATURES`/`FEATURE_LEASE_TTL` — в `internal/packages/config`; добавлены прямые unit-тесты на все ветки общих парсеров. Старый `internal/config` удалён; env-имена, дефолты и ошибки старта не менялись.
- Фаза 5 (`acdc9bd0`): `option go_package` во всех 5 proto обновлён на `github.com/iwwwanow/owo/internal/packages/contracts;contracts`; `internal/contracts` перенесён в `internal/packages/contracts`; `scripts/generate-proto.sh` обновлён под новый путь; `scripts/generate-openapi.sh` переведён на `./internal/apps/gateway`. pb.go перегенерированы официальным `protoc 37.0` (`protoc-37.0-linux-x86_64.zip` во временный каталог, с `include/`), вручную не правились; изменилась только строка `go_package` (и путь файлов). `docs/public/openapi.json` не изменился.
- Фаза 6 (`75f285a6`): обновлены пути пакетов в `CLAUDE.md` и `docs/architecture/services.md`; поиск старых путей `internal/...` в актуальных файлах (журнал исключён) пуст; `.air.toml` не менялся.
- Фаза 7 (`677040ab`): полный гейт и проверка границ импортов выполнены до merge.
- Фаза 8: итоговый дневник, обновление `journal/backlog/2026-12-28_internal-app-pkg-structure.md` (`status: done`) и плана (`status: done`); merge `--no-ff` и push. CI на merge-коммите `81087077`: Docs run `52322332992` success, Release run `52322333150` success.

## Решения и причины

- Общие примитивы конфигов получили экспортируемые имена и fallback-параметры (`ParsePort(raw, fallback)`), чтобы `cmd/*` могли передавать свои дефолты без дублирования логики и без зависимости общих пакетов от сервисов.
- `internal/packages/config` зависит только от `internal/packages/domain` и stdlib; production-импорты `internal/packages/*` не ссылаются на `internal/apps/*` и `cmd/*`.
- Контракты перегенерированы ровно закреплённым `protoc 37.0` и `protoc-gen-go v1.36.11`, чтобы не получить случайный diff версии инструмента.
- Spec-first для gateway и пункт 13 мастер-плана (git-интеграция) не затрагивались; посторонние пользовательские заметки не трогались.

## Проверки

- `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -coverprofile=coverage.out ./...` + фильтр `.pb.go:` — `total: (statements) 100.0%`; все рукописные пакеты, включая `cmd/*` и `internal/packages/config`, 100%.
- `PATH=<protoc37>/bin:$PATH ./scripts/generate-proto.sh` дважды — без diff; `./scripts/generate-openapi.sh` — `docs/public/openapi.json` без diff.
- `go list ./...`: только `cmd/*`, `internal/apps/*`, `internal/packages/*`; старых прямых пакетов в `internal/` нет.
- Границы импортов (`go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./...`): `internal/packages/*` не импортирует `internal/apps/*` и `cmd/*` в production-коде; `internal/packages/config` — только `domain` из внутренних пакетов.
- Поиск старых путей `internal/{core,gateway,renderer,worker,domain,text,contracts,serviceclient,config}` в актуальных файлах пуст (исторические журнальные записи исключены).
- CI после merge: Docs `52322332992`, Release `52322333150` — success; финальный журнальный коммит также запушен и проверен.

## Остаток

- Причина остановки: успех; блокирующих вопросов нет.
- Вне области плана: spec-first для gateway (`journal/backlog/2026-12-28_spec-first-http-go.md`), пункт 13 мастер-плана (git-интеграция).
- Точка продолжения: пункт 13 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md`.
