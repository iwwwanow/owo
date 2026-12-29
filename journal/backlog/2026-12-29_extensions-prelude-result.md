---
status: done
topics: [extensions, layout, manifest, revisions, keys, features, cli]
---
# 2026-12-29 — итог 13a: прелюд контрактного слоя расширений

Реализован пункт 13a мастер-плана по плану `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`; запуск — `journal/runs/2026-12-29_extensions-prelude-contract-layer.md`, дневник — `journal/diary/2026-12-29_extensions-prelude-contract-layer.md`.

## Что сделано

- `internal/packages/layout`: flat-раскладка `OWO_ROOT/{uploads,data,keys,extensions,logs,cache,private}` (по умолчанию `/var/www/owo`), env-overrides `OWO_ROOT`/`PUBLIC_DIR`/`DATA_DIR`/`KEYS_DIR`/`EXTENSIONS_DIR`/`LOGS_DIR`/`CACHE_DIR`/`PRIVATE_DIR`, `ModuleData`, валидация имени инстанса и uploads-relative путей, безопасный резолв без `..` и выхода по симлинкам, `Ensure()`.
- `internal/packages/extensions`: строгий YAML-парсер `config.yaml` (BOM, UTF-8, дубликаты, anchors/merge, один документ, типы, permissions/events/params/scope, allowlist), owner-поля отделены и игнорируются из пакета, `MergeOwnerConfig`, канонический `MarshalConfig`/`MarshalManifest`, проверка OWO-маркера (`// OWO`/`-- OWO`, BOM, CRLF, обычный файл, без симлинков), статусы параметров.
- `internal/apps/core/extensions`: менеджер расширений — `List`/`Get` (ошибка битого расширения в поле `error`, остальные не блокируются), `Install`/`Update`/`SetConfig`, локальный источник только uploads-relative без симлинков/вложенности в обе стороны, снимок с нормализованным `config.yaml` (owner-поля выкинуты из payload), схема ревизий A `<sha256(source)>/<sha256(modulePath)>/<sha256(payload)>` с `.meta.json`, staging/backup в `uploads/.owo.tmp`, атомарная замена с восстановлением при сбое и очисткой orphan при старте/операции, идемпотентный update по тому же content hash, атомарный PATCH owner-конфига через `.owo.tmp`, `enabled`/`trusted`/`allowlist`/`params` с `params.<name>: null` reset и отклонением `null`/неизвестных полей.
- `.owo.tmp` исключён из листинга/контента (`content.Store`), `OpenUpload`/`?static`, `/backup`, git-сканера; sitemap исключает скрытые каталоги; в менеджере расширения скрытые каталоги не сканируются.
- `internal/packages/keystore`: generic `KeyStore` с `EnsureKey`/`KeyPath`, `crypto/rand` 32 байта, атомарная запись temp+rename, `0600`/`0700`, валидация keyID/стратегии пути, отказ симлинков, проверка существующих прав/длины/нулевого ключа, без ключевого материала в ошибках/логах.
- Реестр фич: `ServiceAdmin`, активные `core.extensions`/`gateway.extensions`, зарезервированные disabled `core.server-modules`, `core.events`, `core.script-library`, `gateway.server-modules`, `admin.panel` (публикуется только после регистрации сервиса `admin`); `OWO_DISABLED_FEATURES` знает reserved id.
- gRPC `owo.v1.ExtensionManager` (`proto/owo/v1/extensions.proto`, сгенерированные `contracts/extensions*.pb.go`) в core с гейтингом `core.extensions` (`FailedPrecondition` + `FeatureUnavailable`) и маппингом ошибок; клиент/конвертеры в `serviceclient`.
- Gateway: `/admin/extensions`, `/admin/extensions/item/{path}` (GET/PATCH), `/admin/extensions/install`, `/admin/extensions/update` под зарезервированным префиксом, Bearer `ADMIN_TOKEN`, порядок feature→unset token→method (405 с `Allow`)→auth (401), URL-escape путь по сегментам с отклонением `.`/`..`/пустых/`\`/NUL/битых escape/выхода за uploads, увеличенный write deadline через `ResponseController` (добавлен `Unwrap` у `trackingResponseWriter`), маппинг 400/404/409/413/500, DTO `gateway.*`; OpenAPI перегенерирован (Swagger 2.0), контрактный тест перестроен под несколько методов на путь и новые статусы/DTO/схемы.
- CLI `owo extensions [--json] list|status|install|update|enable|disable|set` поверх core gRPC (`CORE_ADDR`, default `127.0.0.1:9001`), человекочитаемый вывод/`--json`, ненулевые коды ошибок, типизация `--param` по текущему статусу параметра.
- Пути подключены в `cmd/core`/`cmd/worker` (worker DB по умолчанию `$OWO_ROOT/data/worker.db`, `WORKER_DB_PATH` override); обновлены `scripts/dev.sh`, `docker-compose.yml`, `docker-compose.image.yml`, `Dockerfile`, `scripts/install.sh`, `scripts/docker-entrypoint.sh`, `scripts/smoke-container.sh`, документация `docs/architecture/{extensions,services,server-modules}.md`, `docs/guide/{configuration,deployment,getting-started,infrastructure}.md`, `CLAUDE.md`.

## Проверки

- `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...` — зелёные.
- `go test -race -coverprofile=coverage.out ./...` — все пакеты ok; после фильтра `*.pb.go` `go tool cover -func=coverage.filtered.out` → `total: (statements) 100.0%`.
- `./scripts/generate-proto.sh` (protoc 37.0, временный тулчейн) и `./scripts/generate-openapi.sh` — повторная генерация без diff (`git status --porcelain` / `git diff --exit-code` пусты).
- `pnpm docs:build` — зелёный.
- `bash -n`/`sh -n` для изменённых shell-скриптов — зелёные.
- `code-reviewer` по итоговому diff (ветка `feat/extensions-prelude`): замечания разобраны — исправлены проверка `required`-параметров только на итоговом owner-конфиге (пакет с `required: true` без default больше не ломает `ParseConfig`/update при наличии owner value), приоритет зарезервированного префикса по декодированному пути, относительный `KEYS_DIR`, обновление pin/location в метаданных переиспользуемой ревизии, `--json` в CLI не съедается значением флага, устойчивость `Recover` к файлу/симлинку `.owo.tmp` и невалидному backup; SFTP-выдача `.owo.tmp` вынесена в открытую backlog-заметку `journal/backlog/2026-12-29_service-tmp-sftp-exclusion.md`. Полное чтение файлов в память без мягкого лимита остаётся принятым ограничением прелюда (квоты — master-режим, пункт 23).
- Docker-стенд (`docker build`/`smoke-container.sh`) не запускался по решению владельца; контейнерный smoke не проверялся.

## Ограничения и остаток

- 500 MiB per-instance квота, master-режим/k3s, `owo add instance`, envelope/master-child API ключей, `depends-on`, `/backup` по группам, worker-зеркалирование private/`.env`, политика `?static` и OpenAPI 3.1 — вне 13a (пункты 14, 23, 25 мастер-плана и backlog-заметки 2026-12-29).
- `.owo.tmp` исключён из Go-потребителей uploads; штатный OpenSSH `internal-sftp` не умеет скрывать произвольный каталог при root-доступе — SFTP-выдача `.owo.tmp` остаётся ограничением до отдельного решения/SFTP-фильтра (`journal/backlog/2026-12-29_service-tmp-sftp-exclusion.md`). В 13a дополнительно: `.owo.tmp` удаляется после операции, пока пуст; `Recover` не падает на файле/симлинке `.owo.tmp` и игнорирует backup не-каталог; `state.json` и backup остаются в uploads, поэтому SFTP-пользователь считается доверенным владельцем.
- Старые раскладки не мигрируются: новые установки создают flat-раскладку, uploads переносятся вручную.
- Merge `55c5cf4a` в `master`, тег `v2.16.0`, CI Release `52573613932` и Docs `52573613964` зелёные; worktree `feat/server-modules`, `feat/script-library`, `feat/admin-panel` созданы от `55c5cf4a`; пункты 14–16 стартуют после этого.
