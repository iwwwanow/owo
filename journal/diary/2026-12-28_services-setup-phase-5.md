---
status: done
topics: [services, grpc, renderer, core, serviceclient, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 5 (serviceclient и разделение core/renderer)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 5). Предыдущая фаза 4 — коммит `348891b2` `feat(registry): add core feature registry and ServiceRegistry`, дневник — `b695fa8d`; подробности — `journal/diary/2026-12-26_services-setup-phase-4.md`. Фаза 5 — коммит `33a93dd9` `feat(services): split core/renderer and add serviceclient`. Merge/push не выполнялись.
- `internal/domain/pages.go`: страничные read-модели без SEO и `BaseURL` — `Header`, `Page`, `PageResource`, `ChildResource`, `Section`, `PageConfig`, `PageData`, `SitemapEntry`. В `PageResource` добавлены `Path`, `Name`, `Kind`, `CoverPath`, `MarkdownLoaded`, чтобы renderer строил прежний SEO без файлового I/O.
- Перенесены `internal/content` → `internal/core/content`, `internal/imagecache` → `internal/core/imagecache`, `internal/site` → `internal/core/site` (сервис без SEO: `ResourcePage(resourcePath, hostName, domain.PageConfig) domain.PageData`; `MarkdownLoaded=true` только при успешном чтении `.meta/index.md`).
- `internal/renderer`: шаблоны/markdown перенесены из `internal/render`; `SEO`, `BuildSEO`, `ErrorPageData`, `RenderResourcePage`/`RenderResourcePageWithSEO`/`RenderErrorPage`, `RenderSitemap`, `RenderRobots`; gRPC `GRPCServer` с проверкой фич через `FeatureSource` (core `ListFeatures`) и fail-closed `FailedPrecondition` с деталью `FeatureUnavailable`. Renderer импортирует только `contracts`/`domain`/`text`/`serviceclient` из внутренних пакетов.
- gRPC-сервер core (`internal/core/server.go`, `upload.go`, `backup.go`): `GetPageData` (`core.pages`), `OpenUpload` (`core.files`; резолв путей/транслитерации/симлинков/выхода за root остаётся в core, resize через кэш с fallback на оригинал, metadata-first + offset/length chunks), `Backup` (`core.backup`; конкурентность `AlreadyExists`+`BackupInProgress`, лимиты `OutOfRange`+`BackupLimitExceeded`, `Internal` до метаданных, ошибки после метаданных только логируются), `ClearCache` (`core.cache`), `ListSitemapEntries` (`core.sitemap`, обход как раньше, лимит 50000). Гейтинг фич через локальный порт registry (`FeatureRegistry.Status`).
- `internal/serviceclient`: `Dial`, `Client` (Registry/Core/Renderer), `ListFeatures`/`FeatureStatus` (без кэша), `GetPageData`, `OpenUpload` (metadata-first + reader offset/length), `Backup` reader, `ClearCache`, `ListSitemapEntries`, клиентские методы Renderer; конвертеры proto↔domain для PageData/фич/статусов; `Registrar`: `instance_id` (crypto/rand с fallback), регистрация, heartbeat на `lease_ttl/3` из ответа `RegisterService`, перерегистрация с backoff после ошибок/heartbeat, unregister с таймаутом при остановке.
- Proto: добавлен `proto/owo/v1/renderer.proto` (`Renderer`: RenderResourcePage/RenderErrorPage/RenderSitemap/RenderRobots) и поля `PageResource` `path`/`name`/`kind`/`cover_path`/`markdown_loaded` (5–9) в `types.proto`; код перегенерирован `./scripts/generate-proto.sh`.
- Совместимость до фазы 7: `internal/content`, `internal/imagecache`, `internal/site`, `internal/render` стали обёртками/type-alias над новыми пакетами (старый `site.PageData` с `SEO`/`Config.BaseURL` использует `renderer.BuildSEO`; старый `render.Renderer` конвертирует в `domain`); `internal/server` и `cmd/owo` не менялись, их тесты и прежние golden-кейсы HTML/SEO/error/sitemap/robots проходят; для обёрток добавлены compat-тесты.
- Тесты: перенесены/адаптированы тесты core/content, core/imagecache, core/site и renderer; добавлены `internal/renderer/{sitemap,grpc}_test.go`, `internal/core/{server,upload,backup}_test.go` (фейковые stream/file, отключение каждой фичи, детали ошибок), `internal/serviceclient/{convert,client,register,integration}_test.go` — включая интеграционный тест реального loopback gRPC core+renderer+registry через `serviceclient`.

## Решения и причины

- Renderer получает всё для SEO из `PageData`: `Page.Title`/`Description` (Meta), `PageResource.Path`/`Name`/`Kind`/`CoverPath`, raw markdown и `MarkdownLoaded`; чтения файлов в renderer нет, golden-кейсы SEO сохранены.
- `MarkdownLoaded` различает успешно прочитанный пустой `.meta/index.md` и ошибку/отсутствие файла, чтобы fallback описания из Meta совпадал с прежним.
- Core проверяет фичи через локальный порт `FeatureRegistry.Status`; renderer — через core `ListFeatures` без кэша и fail-closed при недоступности core (по плану).
- Auth `/backup`/`/cache/clear` остаётся у gateway (по плану), внутренний gRPC пока без TLS/auth; ошибки zip после отправки metadata только логируются (как в старом HTTP и по плану); неудовлетворительный Range/мульти-диапазон и `416` будут обрабатываться в gateway по `UploadMetadata.Size`.
- Новая proto-схема renderer и дополнительные поля `PageResource` понадобились потому, что в репозитории фактически не было `renderer.proto`/сгенерированного renderer-кода (несмотря на запись фазы 3), а без метаданных ресурса renderer не мог сохранить прежний SEO.

## Проверки

- `./scripts/generate-proto.sh` — без неожиданного diff; изменения только от новых полей/файла.
- `gofmt -l internal cmd` — пусто; `git diff --check` — чисто.
- `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -coverprofile=... ./...` — все рукописные пакеты 100.0%, `internal/contracts` 0.0% (generated); после фильтра `*.pb.go` `go tool cover -func` — `total: (statements) 100.0%`. Временные coverage-файлы в репозитории не оставлены.
- Границы импортов проверены: core не импортирует renderer/gateway/worker; renderer не импортирует core-пакеты (только contracts/domain/text/serviceclient).
- Независимое ревью: блокирующих багов по плану нет; замечания про auth admin-RPC, ошибки zip после metadata, Range/416, отсутствие TLS и отсутствие кэша фич в renderer приняты как ограничения этапа по плану (gateway/следующие фазы).

## Подводные камни

- В фазе 3 `renderer.proto` и `internal/contracts/renderer*.pb.go` отсутствовали, хотя были описаны в дневнике фазы 3; контракт renderer добавлен в фазе 5.
- Старые обёртки и новые пакеты не должны образовать цикл: `internal/site` → `renderer`, `renderer` → только `serviceclient`/`domain`/`text`/`contracts`; `internal/render` → `renderer` + старый `site`.
- `OpenUpload` отдаёт metadata первым сообщением; ошибки после metadata в backup логируются и поток завершается без gRPC-ошибки (соответствие старому поведению/плану).
- Generated `*.pb.go` по-прежнему не редактировать руками и исключать из coverage-гейта; `internal/contracts` остаётся 0% в отчёте.
- В рабочем дереве остаётся пользовательская незакоммиченная заметка `journal/backlog/2026-12-28_internal-app-pkg-structure.md` — не трогалась и в коммит фазы не входила.

## Остаток

- Не выполнено: фазы 6–11 плана (gateway, worker/cmd, per-service конфиги, переходный deploy/dev, полный гейт, обновление дневника/backlog/мастер-плана, merge/push/CI). Merge/push не было.
- Следующий шаг: фаза 6 — `internal/gateway` (HTTP-роутинг/хендлеры/auth/recovery/OpenAPI-аннотации, gRPC-клиенты core/renderer через `serviceclient`, feature gate через core `ListFeatures`, fail-closed 404, порядок проверок фич/маршрутов/AUTH/методов, base URL, `/assets` из `STATIC_DIR`, `http.ServeContent`-адаптер для uploads, маппинг gRPC-ошибок `FailedPrecondition`→404, backup `AlreadyExists`→429, `OutOfRange`→413, `Internal`→500, потоков; перенос HTTP-кейсов, обновление `scripts/generate-openapi.sh` и `docs/public/openapi.json` с переименованием definitions `server.*`→`gateway.*`).

```text
Продолжаем переезд сервисов owo: фаза 6 (gateway).

Контекст:
- Репо: /home/iwwwanow/Projects/iwwwanow_owo, ветка feat/services-setup
- План: /home/iwwwanow/Projects/iwwwanow_owo/journal/plans/2026-12-25_services-setup-migration.md (фаза 6)
- Дневник: /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-28_services-setup-phase-5.md — там решения, подводные камни, остаток; предыдущая запись — /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-26_services-setup-phase-4.md

Сделано: фаза 5 — serviceclient и разделение core/renderer. Коммит 33a93dd9 feat(services): split core/renderer and add serviceclient. Созданы internal/domain/pages.go (страничные read-model), internal/core/{content,site,imagecache}, internal/core/{server,upload,backup}.go (gRPC Core с проверкой фич через локальный registry port), internal/renderer (SEO/HTML/error/sitemap/robots + gRPC Renderer с FeatureSource/ListFeatures), internal/serviceclient (Dial, Client, streams OpenUpload/Backup, convert, Registrar), proto/owo/v1/renderer.proto и дополнительные поля PageResource; old internal/{content,imagecache,site,render} — совместимые обёртки. Проверки: generate-proto без diff, gofmt, go vet ./..., go build ./..., go test -race -coverprofile=... ./... + фильтр *.pb.go = total 100.0%. Merge/push не было.

Остаток: фазы 6–11 плана (gateway, worker/cmd, per-service конфиги, переходный deploy/dev, полный гейт, обновление дневника/backlog/мастер-плана, merge/push/CI). Merge/push не было.

Следующий шаг: фаза 6 — internal/gateway (HTTP-роутинг/хендлеры/auth/recovery/OpenAPI, gRPC core/renderer через serviceclient, feature gate через core ListFeatures, fail-closed 404, порядок проверок, base URL, /assets, ServeContent-адаптер uploads, маппинг FailedPrecondition→404, backup AlreadyExists→429, OutOfRange→413, Internal→500; перенос HTTP-кейсов, scripts/generate-openapi.sh и docs/public/openapi.json с server.*→gateway.*; полный гейт 100%).
```
