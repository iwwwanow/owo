---
status: done
topics: [architecture, go, refactor, release]
---
# 2026-12-15 — архитектурный рефакторинг owo к целевой структуре

## Что сделано

- Выполнены шаги 1–10 плана `journal/plans/2026-12-15_architecture-target-structure.md` в ветке `refactor/architecture-target-structure` от `master` (`23388525`, после релиза v1.12.2).
- Код разложен по целевой структуре: `cmd/owo/main.go` и `internal/{config,content,site,render,imagecache,server}`. Удалены старые `internal/*.go` с тестами и `cmd/main.go` / `cmd/main_test.go`.
- `internal/config`: `Load(getenv)` — единственное чтение `PORT`, `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR`, дефолты подтверждены, порт валидируется (целое 1–65535, падение на старте).
- `internal/content`: модель `Resource`/`Kind`/`Meta`/`Static`, файловый `Store` (`Root`, `Resource`, `Children`, `ResourceLink`, `FileLinkTarget`, `ReadFile`), классификация, `.meta`, cover-файлы, транслитерация, `SafeJoin` и отклонение `..` в `ResolveTransliteratedPath`.
- `internal/site`: модель страницы и `Service.ResourcePage` через собственный порт `Reader`; markdown остаётся исходными данными в `Resource.Markdown`.
- `internal/render`: `MarkdownToHTML` и `Renderer` с однократным парсингом фиксированного списка шаблонов из `TEMPLATES_DIR`, маппингом `site.PageData` в props шаблонов.
- `internal/imagecache`: `Cache` с `New`, `ResizedPath` (ресайз, кэш `{W}x{H}/{path}`, семафор на 3, `.gif` без ресайза) и `Clear`.
- `internal/server`: `Server`, `Handler` (mux `/` + recovery), роутинг, resource/static/resize/backup/cache-clear, редиректы `.link`/`.meta/index.link`, Content-Type, 404/500, логирование `slog`; `/static/*` и uploads static используют `content.SafeJoin`.
- `cmd/owo/main.go`: `config.Load`, конструкторы `content.NewStore`, `site.NewService`, `render.New`, `imagecache.New`, `server.New`; `http.Server` с таймаутами `ReadHeaderTimeout=5s`, `ReadTimeout=30s`, `WriteTimeout=30s`, `IdleTimeout=60s`; graceful shutdown по `SIGINT`/`SIGTERM` с таймаутом 10s и exit code 1 при ошибках.
- Деплой/доки: `Dockerfile` собирает `./cmd/owo`, опечатка `PUBLIC_DIR=/var/www/owwo/shared` исправлена на `/var/www/owo/uploads`, добавлены `STATIC_DIR`/`CACHE_DIR`/`TEMPLATES_DIR`; `docker-compose.yml` и `.air.toml` обновлены, `README.md`/`CLAUDE.md` отражают новую структуру и env.
- Финальный коммит ветки — `refactor(architecture)!: complete target package layout` с `BREAKING CHANGE:` для мажорного релиза при слиянии в `master`; ветка запушена в `origin`.

## Решения и причины

- Следовали Go-идиомам: пакеты по ответственности, интерфейсы у вызывающего (`site.Reader`), ручной wiring в `main`; TS-церемонию `composition`/баррелей из плейбука не переносили.
- `site` не импортирует `render`: `site` отдаёт модель с markdown, `render` конвертирует markdown→HTML и рендерит шаблоны.
- Контракт валидных роутов и ответов v1.12.2 сохранён; усиление безопасности путей (`..`, абсолютные пути) даёт 404 вместо выхода за `PUBLIC_DIR`. Авторизация/лимиты `/backup` и `/cache/clear`, Swagger — отдельные backlog-задачи.
- Шаблоны парсятся один раз при старте из `TEMPLATES_DIR`; ошибка отсутствующих/битых шаблонов — ошибка старта с exit code 1.
- Для тестопригодности без реального listen используются подменяемые `listenAndServe`/`shutdown`/`notifyContext` в `cmd/owo`, `filepathRel` в `server/backup.go`.

## Проверки

- `go vet ./...` — зелёный.
- `go build ./...` — зелёный.
- `go test -race -count=1 -coverprofile=coverage.out ./...` — зелёный: 100.0% statements в `cmd/owo` и всех пакетах `internal/{config,content,imagecache,render,server,site}`, `total: (statements) 100.0%`.
- `.github/workflows/release.yml` не менялся: job `test` проверяет vet/build/race/100% coverage перед release и docker; триггер только push в `master`, поэтому на ветке CI не запускался — локальный прогон эквивалентен команде CI.
- Ветка `refactor/architecture-target-structure` запушена в `origin`; `git log -1` — breaking-коммит с `BREAKING CHANGE`.

## Подводные камни

- Coverage в Go считает statements внутри package-level var с func literal: дефолтные обёртки `ListenAndServe`/`Shutdown` пришлось вынести в именованные функции и покрыть тестами, иначе `cmd/owo` давал 94.3%.
- Старые характеристические тесты `internal` нельзя было удалять до фазы 9 без падения покрытия; новые пакеты тестировались параллельно, старые удалены только после переноса всех кейсов.
- `site` хранит markdown сырым, а `render` всегда прогоняет его через `MarkdownToHTML`; для nil/пустого markdown результат пустой, как раньше при ошибке чтения `index.md`.
- `SafeJoin` отклоняет `..`/абсолютные пути; для `?static` и `/static/*` это меняет только невалидные traversal-запросы.

## Остаток

- Слить ветку `refactor/architecture-target-structure` в `master` и выпустить мажорную версию через semantic-release; затем проверить прод-образ (остаток из v1.12.2).
- Отдельные backlog-задачи: `journal/backlog/2026-12-15_backup-cache-hardening.md` (авторизация/лимиты `/backup` и `/cache/clear`) и `journal/backlog/2026-12-15_swagger-api-docs.md` (Swagger/OpenAPI).
- `docker`/`air` smoke-запуск и smoke прод-образа после релиза не выполнялись.