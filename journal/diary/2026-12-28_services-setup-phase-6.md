---
status: done
topics: [services, gateway, grpc, openapi, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 6 (gateway)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 6). Предыдущая фаза 5 — коммит `33a93dd9`, дневник `journal/diary/2026-12-28_services-setup-phase-5.md`.
- `internal/gateway`: HTTP-фасад поверх gRPC core/renderer через `serviceclient`: роутинг (`/`, `/{path}`, `/assets/{path}`, `/robots.txt`, `/sitemap.xml`, `/backup`, `/cache/clear`), recovery, Bearer-auth, гейтинг фич через core `ListFeatures` без кэша (fail-closed plain 404 при ошибке/неактивной фиче), выбор ветки `?static`→`?api`→pages до проверки фичи (при выключенном `gateway.files` запрос `?static&api` получает 404), `/assets` напрямую из `STATIC_DIR` без core-пакетов.
- Ресурсы/`?api`/`?static`/resize: `GetPageData`, `OpenUpload` с metadata-first и `http.ServeContent`-адаптером (`uploadSeeker`: SeekEnd/SeekStart/SeekCurrent, переоткрытие потока со смещением, Range/HEAD/Last-Modified/Content-Type из metadata), маппинг `FailedPrecondition`→404, `NotFound`/`InvalidArgument`→прежний 404 (HTML или JSON `?api`), `Internal`→HTML 500 / JSON 500.
- Backup: write deadline 10 минут, потоковый `io.Copy` после metadata, маппинг `AlreadyExists`→429, `OutOfRange`→413, `FailedPrecondition`→404, `Internal`/прочее→500 «backup failed»; ошибка потока после заголовков только логируется. Cache clear: 204 или 500/404.
- SEO: `robots.txt`/`sitemap.xml` через renderer/core, `GET/HEAD` иначе 405, ошибки `FailedPrecondition`→404, прочие→500, `baseURL` с `PUBLIC_URL`, TLS, `X-Forwarded-Proto`.
- `cmd/gateway`: загрузка конфига (`config.Load`, `OWO_DISABLED_FEATURES` для gateway), `CORE_ADDR`/`RENDERER_ADDR` (дефолты `127.0.0.1:9001/9002`), регистрация фич gateway через `serviceclient.Registrar`, HTTP-сервер с таймаутами и graceful shutdown.
- `scripts/generate-openapi.sh` переведён на `./cmd/gateway,./internal/gateway`; `docs/public/openapi.json` обновлён — изменены только имена `definitions` `server.*`→`gateway.*` и ссылки на них, пути/методы/параметры/ответы/security не изменились.
- Тесты gateway: HTTP-кейсы против реального in-process стека core+renderer+registry (ресурсы, `?api`, `?static`, resize, Range/HEAD, `/assets`, backup zip/лимиты/ошибки, cache, SEO), гейтинг всех фич и зависимостей, ошибки gRPC/стримов, recovery, baseURL, seeker; `cmd/gateway` — wiring/ошибки/serve. Старый `internal/server` и его тесты не тронуты до фазы 7.

## Проверки

- `gofmt -l`, `git diff --check` — чисто; `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; `internal/gateway` и `cmd/gateway` — 100.0%.
- `./scripts/generate-openapi.sh` — diff только `server.*`→`gateway.*` в `definitions`/`$ref`.

## Остаток

- Не выполнено: фазы 7–11 плана (worker и cmd, per-service конфиги, переходный deploy/dev, полный гейт, журнал/merge/push/CI). Merge/push не было.
- Следующий шаг: фаза 7 — `internal/worker`, `cmd/core|renderer|worker|cli`, удаление `cmd/owo`, `internal/server`, `internal/render` и совместимых обёрток, перенос контрактного теста/HTTP-кейсов в gateway.
