---
status: done
topics: [services, grpc, gateway, worker, docker, migration, diary]
---
# 2026-12-28 — переезд сервисов owo: итоги (core/gateway/renderer/worker)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup` от `master` `bbfdf711`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фазы 1–11), запуск: `journal/runs/2026-12-28_services-setup-migration.md`.
- Пофазные дневники: `2026-12-26_services-setup-phase-1-2.md`, `2026-12-26_services-setup-phase-3.md`, `2026-12-26_services-setup-phase-4.md`, `2026-12-28_services-setup-phase-5.md`, `2026-12-28_services-setup-phase-6.md`, `2026-12-28_services-setup-phase-7.md`, `2026-12-28_services-setup-phase-8.md`, `2026-12-28_services-setup-phase-9.md`, `2026-12-28_services-setup-phase-10.md`.
- Сетап сервисов по `docs/architecture/services.md`: `internal/domain` (чистый пакет без I/O), `internal/text`, `proto/owo/v1` + `internal/contracts` (gRPC `ServiceRegistry`/`Core`/`Renderer`), `internal/core` (content/site/imagecache, реестр фич с lease/TTL и зависимостями, gRPC core), `internal/renderer` (HTML/SEO/error/sitemap/robots, gRPC), `internal/serviceclient` (клиенты, конвертеры, регистрация/heartbeat/перерегистрация), `internal/gateway` (тонкий HTTP-фасад, гейтинг фич fail-closed 404, auth, recovery, OpenAPI, `http.ServeContent`-адаптер uploads, маппинг gRPC-ошибок), `internal/worker` (периодическая очистка кэша через core `ClearCache` с пропуском при неактивной фиче), по-сервисные конфиги `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker`.
- `cmd/core`, `cmd/gateway`, `cmd/renderer`, `cmd/worker`, `cmd/cli` (`owo` help/version); удалены `cmd/owo`, `internal/server`, `internal/render`, `internal/content`, `internal/imagecache`, `internal/site` и совместимые обёртки.
- `docs/public/openapi.json` обновлён только переименованием `definitions` `server.*`→`gateway.*`; контрактный тест перенесён в `internal/gateway/openapi_contract_test.go`.
- Переходный деплой: Dockerfile собирает `/app/{core,gateway,renderer,worker,owo}`, entrypoint-супервизор управляет `sshd` и четырьмя сервисами (перезапуск каждого, graceful stop всех), loopback-адреса по умолчанию; `scripts/smoke-container.sh` проверяет процессы, перезапуски, восстановление HTTP и отдельный fail-closed gateway-контейнер; dev — `scripts/dev.sh`/`scripts/dev-run.sh`, `.air.toml`, `docker-compose.yml`; обновлены README/CLAUDE/docs guide.

## Проверки

- `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` → `total: (statements) 100.0%` (все рукописные пакеты 100.0%).
- `./scripts/generate-proto.sh` и `./scripts/generate-openapi.sh` — без diff; границы импортов соблюдены (`domain` только stdlib, `core` без renderer/gateway/worker, `renderer`/`gateway` без core-пакетов).
- `sh -n`/`bash -n` скриптов — чисто; с согласия владельца `docker build -t owo .` и `./scripts/smoke-container.sh owo:latest` — `container smoke passed` (процессы, перезапуски, fail-closed 404, SFTP, host keys, compose persistence).
- Merge fast-forward в `master` (`a38906c3`) и push; Release CI зелёный (Test/Release/Build and Push Docker Image, тег `v2.14.0`). Docs CI упал на coverage-гейте без фильтра `*.pb.go` (61.1%); исправлен `.github/workflows/docs.yml` (`ed1d523b`), после push Docs и Release зелёные.

## Подводные камни

- В фазе 3 `renderer.proto` фактически отсутствовал до фазы 5 — контракт renderer добавлен в фазе 5 вместе с полями `PageResource`, чтобы renderer строил прежний SEO без файлового I/O.
- Generated `*.pb.go` исключаются из coverage-гейта фильтром `\.pb.go:`; `internal/contracts` в отчёте остаётся 0.0%.
- Feature registry: дубликат `feature id` отклоняется, зависимости/цикл/версия контракта/lease дают inactive с причиной; gateway/renderer/worker читают статус через `ListFeatures` без кэша и при ошибке/недоступности core отвечают fail-closed 404.
- Gateway не импортирует core-пакеты и не читает uploads; путь `/assets` проверяет симлинки локально, `/static` остаётся 404.
- Для неинтерактивного git/push на desktop-hyper может требоваться `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`.

## Остаток

- Вне этого плана: git-интеграция + worker-сканер/SQLite/очередь (пункт 13 мастер-плана остаётся открытым), серверные модули (14), библиотека скриптов (15), админка (16), модель развёртывания A/D, namespaced-раскладка инстанса, объединение OpenAPI модулей core и gateway; открытые заметки `journal/backlog/2026-12-28_internal-app-pkg-structure.md` и `journal/backlog/2026-12-28_spec-first-http-go.md` (пользовательские, не входили в коммиты).
