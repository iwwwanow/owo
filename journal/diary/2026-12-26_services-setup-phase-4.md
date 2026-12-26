---
status: done
topics: [services, features, registry, grpc, diary]
---
# 2026-12-26 — переезд сервисов owo: фаза 4 (реестр фич в core)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 4). Предыдущая фаза 3 — коммит `c2d72ce0`; подробности — `journal/diary/2026-12-26_services-setup-phase-3.md`. Фазы 1–2 — `d8f0c977`, дневник фазы 3 — `72a8e510`. Фаза 4 — коммит `348891b2` `feat(registry): add core feature registry and ServiceRegistry`. Журнальные изменения (дневник/backlog/мастер-план) по плану остаются на фазу 11. Merge/push не выполнялись.
- `internal/domain/feature.go`: feature domain-типы и каталог, чистый stdlib (только `slices`):
  - `FeatureContractVersion = 1`; константы сервисов `core`, `renderer`, `gateway`, `worker`; константы ID фич; `FeatureRequirement{ID, ContractVersion}`, `Feature{ID, ContractVersion, Requires, Enabled}`, `FeatureState` (`active`/`inactive`), `FeatureStatus{ID, ContractVersion, Requires, Enabled, State, Reason, Service}`; константы причин inactive: `disabled by config`, `service lease expired`, `unknown dependency`, `dependency cycle`, `contract version mismatch`, `dependency inactive`; `Catalog(service)` возвращает изолированные копии (неизвестный сервис → `nil`), `KnownFeature(id)`.
  - Полный каталог из плана, все `contractVersion` 1, `enabled` true: core — `core.content` [], `core.pages` [core.content], `core.files` [core.content], `core.cache` [], `core.backup` [core.content], `core.sitemap` [core.content]; renderer — `renderer.pages` [core.pages], `renderer.robots` [], `renderer.sitemap` [core.sitemap]; gateway — `gateway.assets` [], `gateway.pages` [renderer.pages], `gateway.api` [core.pages], `gateway.files` [core.files], `gateway.backup` [core.backup], `gateway.cache` [core.cache], `gateway.robots` [renderer.robots], `gateway.sitemap` [renderer.sitemap]; worker — `worker.cache-cleanup` [core.cache].
- `internal/config/features.go`: `EnvDisabledFeatures = OWO_DISABLED_FEATURES`, `EnvFeatureLeaseTTL = FEATURE_LEASE_TTL`, `DefaultFeatureLeaseTTL = 30s`; `ParseFeatureLeaseTTL(raw)` проверяет положительную duration, default 30s; `ParseDisabledFeatures(service, raw)`: свои ID фич становятся `disabled=true`, известные чужие ID других сервисов игнорируются (общий env), ID, неизвестные всему каталогу, — startup-ошибки, пустые токены (`"a,"`, `",a"`, `" "`) — ошибки; возвращает `map[string]bool`.
- `internal/core/registry/registry.go`: in-memory `Registry` с `sync.Mutex`, инжектированными часами `func() time.Time`, lease TTL, локальные фичи core засеяны из `domain.Catalog("core")` с disabled-флагами из `OWO_DISABLED_FEATURES`; `Options{LeaseTTL, Clock, DisabledFeatures}`, `New(opts)` с default: nil clock → `time.Now`, неположительный lease TTL → `config.DefaultFeatureLeaseTTL` (30s); `NewFromEnv(getenv, clock)` читает `FEATURE_LEASE_TTL` и `OWO_DISABLED_FEATURES` для core и возвращает registry или startup-ошибку.
  - `Register(RegisterRequest{Service, InstanceID, Features})` валидирует непустые service/instance/feature ID/requirement ID; дубликат feature ID внутри одного запроса → сентинели `ErrInvalidArgument`; удалённая регистрация для локального сервиса `core` → `ErrAlreadyExists`; feature ID, принадлежащий другому сервису, → `ErrAlreadyExists` без изменения существующей регистрации; замещающая регистрация того же сервиса с новым `instance_id` заменяет всю запись, heartbeat/unregister старого инстанса игнорируются; expiry `now + leaseTTL`; возвращает TTL и все вычисленные статусы.
  - `Heartbeat(service, instanceID)`: пустые аргументы → `ErrInvalidArgument`; неизвестный сервис, локальный core, чужой/старый инстанс или истёкший lease (`now >= expiresAt`, точная граница — expired) → `ErrNotFound` (клиент должен перерегистрироваться); иначе продлевает expiry `now + leaseTTL` и возвращает TTL.
  - `Unregister(service, instanceID)`: пустые аргументы → `ErrInvalidArgument`; неизвестный/локальный/устаревший инстанс — `nil` no-op, текущую регистрацию не трогает; совпадающий инстанс удаляет запись (фичи исчезают из `ListFeatures`).
  - `ListFeatures()` возвращает статусы, отсортированные по feature ID, включая фичи истёкшего сервиса как inactive; `Status(featureID)` — поиск.
  - Вычисление статуса: active только если lease сервиса валиден, фича enabled и все `requires` разрешаются в active-фичи; иначе inactive с reason. Приоритет: lease expired (для удалённой истёкшей записи) → disabled by config → dependency cycle → проверки зависимостей (unknown dependency, contract version mismatch, dependency inactive); причины с деталями включают `: <dep id>`. Детекция цикла помечает членов цикла `dependency cycle`, а только их зависимых — `dependency inactive`. Восстановление/регистрация зависимости делает зависимые active автоматически на следующем чтении.
  - Feature ID остаются принадлежащими последней регистрации даже после истечения lease (другой сервис не может их захватить) до перерегистрации владельца или unregister; это намеренно и отмечено комментарием.
- `internal/core/registry/grpc.go`: `GRPCServer`, встраивающий `contracts.UnimplementedServiceRegistryServer`, `NewGRPCServer(registry)`; адаптеры proto↔domain для `RegisterService`/`Heartbeat`/`Unregister`/`ListFeatures`; `durationpb.New(ttl)` как `lease_ttl` в ответах регистрации и heartbeat; маппинг сентинел-ошибок в gRPC `InvalidArgument`/`AlreadyExists`/`NotFound`, fallback `Internal`.
- Тесты:
  - `internal/domain/feature_test.go`: точный каталог по плану для всех сервисов, изолированные копии, `KnownFeature`.
  - `internal/config/features_test.go`: lease TTL default/valid/invalid; disabled-парсинг empty/own/foreign/unknown/empty tokens.
  - `internal/core/registry/registry_test.go`: начальные core-фичи active/сортированные, default `New`, `NewFromEnv` defaults/overrides/errors, фейковые часы lease/heartbeat/expiry/re-register/replacement/old instance ignored/unregister, зависимости/transitive restore/version mismatch/disabled/unknown/cycle, дубликаты ID внутри запроса и между сервисами/rejected replacement сохраняет старую регистрацию/remote core rejection, ошибки валидации, rejected takeover фич истёкшего владельца, no-op unregister истёкшего старого инстанса, переход disabled+lease, конкурентный disabled/lease race-тест с `-race`. Фейковые часы с mutex.
  - `internal/core/registry/grpc_test.go`: настоящий in-process gRPC сервер/клиент на loopback для всех 4 RPC, proto-конверсия requires/enabled/state/reason/service, TTL-ответы, коды `AlreadyExists`/`InvalidArgument`/`NotFound`, `toGRPCError` Internal fallback.
- Независимое кодовое ревью не нашло блокирующих багов; его пункты о sticky ownership после lease expiry и нулевом TTL в прямом `New` закрыты (комментарий + тест; default TTL 30s для `<=0`).

## Решения и причины

- Каталог для всех сервисов живёт в чистом `internal/domain`, чтобы каждый сервис мог публиковать локальные фичи и валидировать только свои disabled ID, не импортируя пакеты core.
- Реестр в `internal/core/registry`; локальные фичи core засеяны напрямую без lease, удалённые сервисы регистрируются через gRPC.
- Sticky владение feature ID после lease expiry не даёт другому сервису захватить ID, пока сервис временно недоступен; unregister их освобождает, а перерегистрация того же сервиса заменяет запись.
- Heartbeat по истёкшей/неизвестной/устаревшей регистрации возвращает `NotFound`, чтобы `serviceclient` мог запустить перерегистрацию с backoff (фаза 5); unregister идемпотентен (no-op для stale/unknown).
- Неуспешное/inactive состояние фичи — fail-closed через явные state+reason; отсутствие также трактуется потребителями как inactive.
- `New(Options{})` с неположительным lease TTL даёт 30s — тот же default, что и из env.

## Проверки

- `gofmt -w internal` — без diff/ошибок.
- `go vet ./...` — зелёный; `go build ./...` — зелёный.
- `go test -race -coverprofile=coverage.out ./...` — все рукописные пакеты 100.0% statements, `internal/contracts` 0.0% (generated); после фильтра `*.pb.go` (`awk 'NR == 1 || $0 !~ /\.pb\.go:/' coverage.out > coverage.filtered.out`) `go tool cover -func=coverage.filtered.out` — `total: (statements) 100.0%`. `coverage.out` и `coverage.filtered.out` удалены.
- После коммита рабочее дерево чистое (новый дневник будет закоммичен отдельно).
- Не запускалось: docker build/smoke (не нужно для этой фазы); merge/push не делались.

## Подводные камни

- Generated `*.pb.go` по-прежнему исключены из coverage-гейта; generated-файлы руками не редактировать.
- Граница истёкшего lease — `now >= expiresAt`; heartbeat после expiry молча не оживляет регистрацию, требуется перерегистрация.
- Приоритет inactive-причин: lease expired → disabled → dependency cycle → проверки зависимостей; цикл помечает только членов цикла, зависимые получают `dependency inactive`.
- Sticky feature ID: истёкший, но не unregister-нутый сервис блокирует захват ID другим сервисом; тест покрывает это.
- Прямой `New(Options{})` с неположительным lease TTL даёт 30s, как env default.
- Ограничения плана остаются: не реализовывать git/worker-сканер, не менять namespaced-раскладку инстанса и installer, не выбирать модель A/D и не делать DinD, не трогать auth/identity, Lua-модули, админку; не менять публичный HTTP-контракт (кроме планового `server.*`→`gateway.*`); не снижать гейт 100%.

## Остаток

- Не выполнено: фазы 5–11 плана (`internal/serviceclient`, разделение core/renderer, gateway, worker/cmd, per-service конфиги, переходный deploy/dev, полный гейт, обновление дневника/backlog/мастер-плана, merge/push/CI). Merge/push не было.
- Следующий шаг: фаза 5 — `internal/serviceclient` (dial, `ListFeatures`, gRPC-клиенты Core/Renderer с OpenUpload/ranged/backup streams, регистрация/heartbeat на TTL/3 с TTL из `RegisterServiceResponse`, backoff/перерегистрация после ошибок/рестарта core, `instance_id`, unregister); переместить `internal/{content,site,imagecache}` в `internal/core/{content,site,imagecache}`; page read models — в domain без SEO, SEO/SEO-head/`ErrorPageData` — в `internal/renderer`; gRPC-серверы core (page data, OpenUpload/ranged/resize, backup stream, `ClearCache`, sitemap entries; проверки фич через локальный registry port; path/symlink/root resolution остаётся в core) и renderer (page/error/sitemap/robots; проверка фич через core `ListFeatures`; SEO description из `PageData.Resource.Markdown`/`Meta.Description` без файлового I/O); сохранить compatibility aliases/wrappers для старых `internal/server`/`cmd/owo` и тестов до фазы 7, чтобы полный гейт оставался зелёным; приёмка — `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` с фильтром `*.pb.go` = 100% рукописного кода; core не импортирует renderer/gateway/worker; renderer импортирует только contracts/domain/text/config/serviceclient; SEO/HTML/error/sitemap/robots проходят прежние golden-кейсы.

```text
Продолжаем переезд сервисов owo: фаза 5 (serviceclient и разделение core/renderer).

Контекст:
- Репо: /home/iwwwanow/Projects/iwwwanow_owo, ветка feat/services-setup
- План: /home/iwwwanow/Projects/iwwwanow_owo/journal/plans/2026-12-25_services-setup-migration.md (фаза 5)
- Дневник: /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-26_services-setup-phase-4.md — там решения, подводные камни, остаток; предыдущая запись — /home/iwwwanow/Projects/iwwwanow_owo/journal/diary/2026-12-26_services-setup-phase-3.md

Сделано: фаза 4 — реестр фич в core. Коммит 348891b2 feat(registry): add core feature registry and ServiceRegistry. Предыдущие: c2d72ce0 (фаза 3), d8f0c977 (фазы 1–2), 72a8e510 (дневник фазы 3). Созданы: internal/domain/feature.go (FeatureContractVersion=1, каталог всех сервисов, Catalog/KnownFeature, чистый stdlib), internal/config/features.go (OWO_DISABLED_FEATURES, FEATURE_LEASE_TTL, DefaultFeatureLeaseTTL=30s, ParseFeatureLeaseTTL/ParseDisabledFeatures), internal/core/registry/registry.go (in-memory Registry: Register/Heartbeat/Unregister/ListFeatures/Status, lease/TTL/зависимости/циклы/sticky ownership, инжекция часов), internal/core/registry/grpc.go (GRPCServer: RegisterService/Heartbeat/Unregister/ListFeatures, lease_ttl, маппинг ошибок). Тесты: internal/domain/feature_test.go, internal/config/features_test.go, internal/core/registry/registry_test.go, internal/core/registry/grpc_test.go. Решения: каталог всех сервисов в чистом internal/domain; реестр в internal/core/registry, локальные фичи core без lease; sticky ownership ID после lease expiry; heartbeat истёкшей/неизвестной/устаревшей регистрации — NotFound для перерегистрации с backoff; fail-closed через state+reason. Проверки: gofmt -w internal без diff, go vet ./..., go build ./..., go test -race -coverprofile=coverage.out ./... — 100% рукописного кода после фильтра *.pb.go (total: (statements) 100.0%), coverage.out/coverage.filtered.out удалены, дерево чистое. Независимое ревью без блокирующих багов.

Остаток: фазы 5–11 плана (serviceclient и разделение core/renderer, gateway, worker/cmd, per-service конфиги, переходный deploy/dev, полный гейт, обновление дневника/backlog/мастер-плана, merge/push/CI). Merge/push не было.

Следующий шаг: фаза 5 — internal/serviceclient (dial, ListFeatures, gRPC-клиенты Core/Renderer с OpenUpload/ranged/backup streams, регистрация/heartbeat на TTL/3 с TTL из RegisterServiceResponse, backoff/перерегистрация после ошибок/рестарта core, instance_id, unregister); переместить internal/{content,site,imagecache} в internal/core/{content,site,imagecache}; page read models — в domain без SEO, SEO/SEO-head/ErrorPageData — в internal/renderer; gRPC-серверы core (page data, OpenUpload/ranged/resize, backup stream, ClearCache, sitemap entries; проверки фич через локальный registry port; path/symlink/root resolution остаётся в core) и renderer (page/error/sitemap/robots; проверка фич через core ListFeatures; SEO description из PageData.Resource.Markdown/Meta.Description без файлового I/O); сохранить compatibility aliases/wrappers для старых internal/server/cmd/owo и тестов до фазы 7; приёмка — go vet ./..., go build ./..., go test -race -coverprofile=coverage.out ./... с фильтром *.pb.go = 100% рукописного кода; core не импортирует renderer/gateway/worker; renderer импортирует только contracts/domain/text/config/serviceclient; SEO/HTML/error/sitemap/robots проходят прежние golden-кейсы.
```
