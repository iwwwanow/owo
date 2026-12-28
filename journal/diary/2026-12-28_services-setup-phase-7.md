---
status: done
topics: [services, worker, cmd, cli, refactor, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 7 (worker и cmd)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 7). Предыдущая фаза 6 — коммиты `c7ab3369`/`319af4bf`, дневник `journal/diary/2026-12-28_services-setup-phase-6.md`.
- `internal/worker`: `Worker` с `Run(ctx)` (тикер `CACHE_CLEANUP_INTERVAL`) и `CleanupOnce(ctx)` — проверка фичи `worker.cache-cleanup` через `FeatureStatus` (ошибка/отсутствие/неактивная фича → пропуск с логом без вызова очистки), вызов `ClearCache`, `FailedPrecondition` логируется как пропуск, прочие ошибки — warn.
- `cmd/core`: конфиг, `registry.NewFromEnv` (core-фичи, `FEATURE_LEASE_TTL`, `OWO_DISABLED_FEATURES` только core id), gRPC-сервер `ServiceRegistry`+`Core` на `CORE_LISTEN_ADDR` (дефолт `127.0.0.1:9001`), graceful shutdown с таймаутом и force stop.
- `cmd/renderer`: конфиг, валидация `OWO_DISABLED_FEATURES` для renderer, `CORE_ADDR`/`RENDERER_LISTEN_ADDR` (дефолты `127.0.0.1:9001/9002`), рендерер из `TEMPLATES_DIR`, регистрация фич renderer в core с heartbeat/перерегистрацией, gRPC-сервер `Renderer`, graceful shutdown и unregister.
- `cmd/worker`: конфиг, валидация `OWO_DISABLED_FEATURES` для worker, регистрация фичи `worker.cache-cleanup` в core, запуск `worker.Run` с интервалом `CACHE_CLEANUP_INTERVAL`, остановка по сигналу с unregister.
- `cmd/cli`: минимальный `owo` — `help`/`version`/код возврата 2 на неизвестную команду, без серверной логики; help не обещает init/backup/diagnostics.
- Удалены `cmd/owo`, `internal/server`, `internal/render`, `internal/content`, `internal/imagecache`, `internal/site` и их старые тесты/совместимые обёртки. Контрактный тест OpenAPI перенесён в `internal/gateway/openapi_contract_test.go` (проверяет `docs/public/openapi.json` и все HTTP-контрактные кейсы через gateway; определения `gateway.*`), добавлены проверки алиасов/симлинков в gateway.
- Тесты `cmd/*`: wiring/ошибки/env, serve/graceful shutdown (ошибка, уже остановленный сервер, graceful, ошибка после shutdown, таймаут с force stop), CLI.

## Проверки

- `gofmt -l`, `git diff --check` — чисто; `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; все рукописные пакеты, включая `cmd/*`, `internal/worker`, `internal/gateway`, — 100.0%.

## Остаток

- Не выполнено: фазы 8–11 плана (per-service конфиги, переходный deploy/dev, полный гейт, журнал/merge/push/CI). Merge/push не было.
- Следующий шаг: фаза 8 — развести `internal/config` по сервисам (core/gateway/renderer/worker), валидация своих id `OWO_DISABLED_FEATURES` и ошибки старта, покрытие 100%.
