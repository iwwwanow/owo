---
status: done
topics: [server, modules, lua, sqlite, events, openapi, backup, private, result]
---
# 2026-12-29 — итог пункта 14: серверные модули и серверный рантайм

Реализован пункт 14 мастер-плана по плану `journal/plans/2026-12-29_server-modules-runtime.md`; запуск — `journal/runs/2026-12-29_server-modules-runtime.md`, дневник — `journal/diary/2026-12-29_server-modules-runtime.md`.

## Что сделано

- `.meta`-раскладка серверных модулей в `ExtensionManager`/маркере/мутациях: физически `<target-dir>/.meta/{index.lua,config.yaml}`, логический `Path`/URL/данные `<target-dir>`, установка/обновление в существующую директорию сохраняет пользовательский контент, ревизия/хеш считаются только по `.meta`, корневой `.meta` запрещён; параметры манифеста допускают `_` (для owner-параметра `max_length`).
- `internal/apps/core/modules`: in-process `gopher-lua` рантайм с отдельным `LState`, песочницей (запрещены `os`/`io`/`package`/`debug`/`loadfile`/`dofile`/`load`/`require`/`collectgarbage`/`print` и др.), правами/trust, параметрами, instruction/time/body/response/data/http-лимитами, атомарным reload с fingerprint и сохранением предыдущей рабочей версии при ошибке, per-path JSONL-логами; `owo.route`/`owo.error`, JSON Schema-подмножество params/body/responses, валидация входа/выхода, 400/405/413/500/504, `owo.db.table` CRUD, `owo.config.get`, `owo.env`, `owo.log`, `owo.http.request`, `owo.events.on/emit`.
- Данные модуля: SQLite `data/<scope>/module.db` (WAL, `user_version`-миграции, `_owo_records`, квота `MODULE_MAX_DATA_BYTES`, запись `created_at` хостом); plaintext по решению владельца Q4, риск и будущая задача — `journal/backlog/2026-12-29_module-data-encryption-at-rest.md`.
- События v1: durable outbox `data/events.db` (`events`/`deliveries`), `resource.changed`/`resource.deleted` от worker/git (включая pull-удаления), `instance.started` после начальной загрузки модулей, подписки из манифеста, at-least-once/backoff/`EVENT_MAX_ATTEMPTS`/dead-letter, стабильный `event_id`, фильтрация `resource.*` по scope и `scope.children`; `core.events` активна. Retention/лимит payload — `journal/backlog/2026-12-29_events-retention-and-payload-limits.md`.
- gRPC `ServerModules` (`proto/owo/v1/modules.proto`), `serviceclient`, gateway dispatch с проверкой path traversal и feature-gating, резервные маршруты всегда впереди; gateway ограничивает тело запроса модулей `MODULE_MAX_REQUEST_BYTES` до буферизации.
- OpenAPI 3.1: `internal/packages/openapi31` (декларативные Go-описания, структурный чекер/JSON Schema-валидатор, `gateway.json`), `scripts/generate-openapi.sh` без swag, `docs/public/openapi.json` 3.1, gateway `GET /openapi.json` (merge активных модулей), `ServerModules.GetOpenAPI`, CLI `owo openapi [--base]`, контрактные тесты.
- Бэкапы: `GET /backup` JSON-индекс групп, `/backup/{uploads,keys,data,private,extensions,logs}` и `/backup/all`, streaming zip, SQLite-снимки `VACUUM INTO` во временный `0700` вне uploads с очисткой и fail-closed до заголовков, исключения `cache`/`.owo.tmp`/невалидных и внешних/директорных symlink/`.db-wal`/`.db-shm`/plaintext `.env*` (symlink на `.env` тоже исключён по resolved-цели), включён `private/**/.env.encrypted`, общие лимиты `BACKUP_MAX_BYTES`/`FILES` на весь архив (включая cumulative `all`), ошибки потока возвращаются, один активный архив (429), индекс не блокируется.
- Sensitive-политика: `.env`/`.env.*` скрыты из всех HTTP-запросов/листингов/`?api`/sitemap/бэкапа/git-сканера и алиасов; `index.lua`/`config.yaml`/`.meta` и остальные файлы доступны.
- Worker `worker.private` (requires `core.server-modules`): зеркалирование структуры uploads в `private/` без удаления private-only файлов, шифрование `.env` AES-256-GCM ключом `keys/secrets.key` в `private/<scope>/.env.encrypted`, проверка стабильности файла до удаления plaintext, no-clobber публикация ключа (temp+hardlink), tolerant mkdir race.
- Use-case модули: `examples/server-modules/graffiti-wall` и `examples/server-modules/flowers-comments` с `config.yaml`/`index.lua` и owner-параметром `max_length`; Go-интеграционный тест устанавливает их через gRPC/CLI-контракт в существующую директорию, выполняет CRUD без админки, проверяет скрытие `.env`, логи, reload/disable и merged OpenAPI.
- Документация: `docs/architecture/{server-modules,extensions,services}.md`, `docs/guide/{configuration,deployment,content,infrastructure}.md`, `docs/api/index.md`, `CLAUDE.md`, `scripts/smoke-container.sh` (только синтаксис; Docker не запускался).

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто; `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...` — зелёные.
- `go test -race -coverprofile=coverage.out ./...` — все пакеты ok; после фильтра `*.pb.go` `go tool cover -func=coverage.filtered.out` → `total: (statements) 100.0%`.
- `./scripts/generate-proto.sh` (protoc 37.0) и `./scripts/generate-openapi.sh` — повторная генерация без diff (`sha256` стабильны).
- `pnpm docs:build` — зелёный; `bash -n scripts/smoke-container.sh` — зелёный.
- Два раунда `code-reviewer` по итоговому diff; замечания разобраны: symlink на `.env` в бэкапе, совокупные лимиты `/backup/all`, возврат ошибок zip-потока, fingerprint reload и сохранение предыдущей версии при ошибке, резервные scope, instruction vs timeout статусы, ошибка чтения `index.lua`/`sql.Open`, `scope.children`-фильтрация событий, gateway cap тела запроса, стабильность `.env` при шифровании, гонка `mkdir` в keystore; остаточные риски вынесены в backlog/документацию (память Lua Q2, retention/payload событий, plaintext module DB).
- Docker-стенд/`smoke-container.sh` не запускались по решению владельца.

## Интеграция

- Коммиты ветки `feat/server-modules`: `ef9942b5 docs(journal): add server modules plan and start run`, `d67fb1b8 feat(server-modules): implement Lua modules, events, OpenAPI 3.1 and backups`; merge `--no-ff` в `master` — `48478d41 Merge branch 'feat/server-modules'`, push в `origin/master` выполнен.
- CI на `48478d41`: Release run `52593244939` (Test/Release/Build and Push Docker Image) — success, Docs run `52593244947` — success; semantic-release создал тег `v2.17.0`.
- Остаточные открытые заметки: `journal/backlog/2026-12-29_module-data-encryption-at-rest.md`, `journal/backlog/2026-12-29_events-retention-and-payload-limits.md`, внешние вебхуки `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`, passphrase-защита архивов `journal/backlog/2026-12-25_backup-core-streaming-keys.md`.
