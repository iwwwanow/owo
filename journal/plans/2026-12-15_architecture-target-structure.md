---
status: done
topics: [architecture, go, refactor]
---
# 2026-12-15 — Архитектурный рефакторинг owo к целевой структуре

## Порядок работ

1. [x] Создать ветку от `master` и зафиксировать план переноса — `git switch -c refactor/architecture-target-structure`; приёмка: ветка чистая, план и ссылка в `planning.md` на месте.
2. [x] Выделить `internal/config`: однократное чтение env и валидация — `go test -race -coverprofile=coverage.out ./internal/config && go tool cover -func=coverage.out`; приёмка: 100% statement, дефолты и ошибки покрыты, роуты не меняются.
3. [x] Перенести `internal/content`: модель, классификация, `.meta`, пути и файловый `Store` — `go test -race ./internal/content`; приёмка: 100% statement, ответы и ошибки совпадают с текущими.
4. [x] Выделить `internal/site`: модель страницы и сервис через порт `Reader` — `go test -race ./internal/site`; приёмка: props страницы совпадают с golden-кейсами текущего handler.
5. [x] Выделить `internal/render`: парсинг шаблонов один раз при старте и markdown→HTML — `go test -race ./internal/render`; приёмка: HTML совпадает с текущим, `TEMPLATES_DIR` читается из конфига.
6. [x] Выделить `internal/imagecache`: ресайз, дисковый кэш, семафор, `Clear` — `go test -race ./internal/imagecache`; приёмка: пути кэша и ошибки совпадают с текущими.
7. [x] Перенести `internal/server`: роутинг, хендлеры, Content-Type, backup, cache/clear, 404/500, slog — `go test -race ./internal/server`; приёмка: HTTP-контракт роутов прежний, 100% statement.
8. [x] Собрать `cmd/owo/main.go`: `config.Load`, конструкторы, `http.Server` с таймаутами и graceful shutdown — `go build ./... && go test -race ./cmd/owo`; приёмка: wiring и shutdown покрыты тестами.
9. [x] Удалить старый пакет `internal` и обновить Dockerfile/air/compose/README под новые env — `go vet ./... && go test -race -coverprofile=coverage.out ./...`; приёмка: `total: (statements) 100.0%`, опечатка `PUBLIC_DIR` исправлена.
10. [x] Обновить журнал и закоммитить breaking change — `git log -1 --stat`; приёмка: коммит `refactor(architecture)!:` с `BREAKING CHANGE`, ветка готова к мажорному релизу.

## Цель и приёмка

Код owo разложен по целевой структуре из `journal/backlog/2026-12-15_architecture-target-structure.md`: `cmd/owo/main.go` + `internal/{config,content,site,render,imagecache,server}`. Зависимости идут только внутрь, интерфейсы объявлены у вызывающего, конкретные реализации связываются в `main`. `go vet ./...`, `go build ./...` и `go test -race -coverprofile=coverage.out ./...` зелёные, покрытие statement 100% по всем пакетам и `cmd/owo`. Поведение существующих роутов не меняется: `GET /{path}`, `GET /{path}?static` с ресайзом и без, `GET /static/{path}`, `GET /backup`, `POST /cache/clear`, редиректы `.link`/`.meta/index.link`, коды ответов и заголовки — как в v1.12.2.

## Контекст и ограничения

- **Статус:** завершено (2026-12-15). Ветка `refactor/architecture-target-structure` от `master` (`23388525`, после v1.12.2); шаги 1–10 выполнены, финальный breaking-коммит готовит мажорный релиз при слиянии в `master`.
- **Целевая структура** (подтверждена в backlog): `internal/config`, `internal/content/{resource,classify,paths,meta,store}.go`, `internal/site/{model,service}.go`, `internal/render/{markdown,renderer}.go`, `internal/imagecache/cache.go`, `internal/server/{server,resource,static,backup,cache,respond}.go`, `cmd/owo/main.go`.
- **Зависимости:** `server` → `site`, `render`, `imagecache`, `content`; `render` → `site`; `site` → `content` только типами через свой порт `Reader`. `site` не импортирует `render`: модель страницы отдаёт исходный markdown/данные, `render` делает markdown→HTML и рендер шаблона.
- **Env и дефолты:** `PORT=3000`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`. Для `air` без контейнера нужен `TEMPLATES_DIR=web/templates`; опечатка `PUBLIC_DIR=/var/www/owwo/shared` в Dockerfile исправляется в фазе 9.
- **Текущее состояние:** код перенесён в `cmd/owo` и `internal/{config,content,site,render,imagecache,server}`, старые `internal/*.go` и `cmd/main.go` удалены; тесты всех пакетов дают 100% statement, CI job `test` по-прежнему проверяет vet/build/race/100% coverage перед release и docker.
- **Вне области:** авторизация и лимиты `/backup` и `/cache/clear` (`journal/backlog/2026-12-15_backup-cache-hardening.md`), Swagger/OpenAPI (`journal/backlog/2026-12-15_swagger-api-docs.md`), новые UI/контент-фичи.
- **Тесты:** только stdlib `testing`/`httptest`/`t.TempDir`, без новых зависимостей. Покрытие не снижается ни на одной фазе; characterization-кейсы переносятся в новые пакеты, а не удаляются.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| Контракт роутов и ответов сохраняется на всех фазах | Задача — перенос ответственностей, а не изменение поведения; безопасность служебных роутов вынесена в отдельный backlog | Менять коды/заголовки/формат ответов по ходу переноса |
| `config.Load(getenv)` — единственное чтение env, ошибка на невалидном значении | Падение на старте вместо `NaN`/нулевого порта в середине работы; тесты без глобального состояния | `os.Getenv` по файлам и молчаливый fallback |
| Go-идиомы: пакеты, интерфейсы у вызывающего, wiring в `main` | Соответствует текущей договорённости и плейбуку без TS-церемонии `composition`/баррелей | Копировать TS-дерево слоёв и eslint-скоупы |
| Шаблоны разбираются один раз при старте из `TEMPLATES_DIR` | Убирает текущий `template.ParseFiles` на каждый запрос и мёртвую map `web/templates/*.html` | Оставить parse-per-request ради минимального diff |
| `http.Server` с таймаутами и graceful shutdown в `main` | Надёжность приложения по `arch-rel-05`/`arch-rel-01`: нет вечного ожидания и обрывов соединений при рестарте | `http.ListenAndServe` без таймаутов |
| Коммиты фаз — обычные refactor/feat; финальный коммит ветки — breaking change | Semantic-release запустится только после слияния в `master`; мажорный релиз должен явно получить `!`/`BREAKING CHANGE` | Переписывать историю ветки ради одного коммита |
| `POST /cache/clear` и `/backup` переносятся как есть | Их авторизация, лимиты и семантика очистки — отдельная задача; контракт v1.12.2 фиксируется тестами | Смешивать hardening с архитектурным переездом |

## Фазы

### 1. Ветка и план (сделано)

- Ветка `refactor/architecture-target-structure` создана от `master`; план записан в этот файл, ссылка добавлена в `journal/planning.md`.
- Проверка/приёмка: `git status` чистый после коммитов фазы; план соответствует backlog.
- Откат: `git switch master && git branch -D refactor/architecture-target-structure`.

### 2. Конфиг (сделано)

- `internal/config/config.go`: `Load(getenv)` читает `PORT`, `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR` один раз, подставляет дефолты, валидирует порт (целое 1–65535) и возвращает `Config`; ошибка на невалидном порте.
- `internal/config/config_test.go`: дефолты, полный override, частичный override, невалидные порты (`not-a-port`, `0`, `65536`, `-1`), 100% statement.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./...` зелёный, общий `total: (statements) 100.0%`; старые роуты и `cmd/main.go` не менялись.
- Откат: revert коммита фазы; поведение v1.12.2 не затронуто.

### 3. Content (сделано)

- Модель `Resource`, `Kind`, `Meta`, `Static`; классификация по расширениям; чтение `.meta` и cover-файлов; ссылки `.link` и наследование cover; транслитерация и резолв сегментов; безопасный резолв путей в пределах `PUBLIC_DIR`; файловый `Store` с операциями чтения/листинга/чтения markdown/ссылками.
- Добавлены `internal/content/{resource,classify,paths,meta,store}.go` и `*_test.go`: `Classify`, `IsVideoExt`, `TransliterateToLatin`, `TransliteratePathSegments`, `ResolveTransliteratedPath` (с отклонением `..`), `SafeJoin`, модель `.meta`/cover, `Store` (`Root`, `Resource`, `Children`, `ResourceLink`, `FileLinkTarget`, `ReadFile`).
- Характеристические кейсы старого `internal` перенесены в `internal/content`; старые тесты `internal` остаются до фазы 9, чтобы не уронить их покрытие; `server`/`site` получают данные только через `Store`.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./internal/content` — 100%, общий `total: (statements) 100.0%`, все старые кейсы классификации/меты/ссылок/транслитерации и новые safe-resolve/safe-join кейсы зелёные.
- Откат: revert фазы; старые пакеты продолжают работать.

### 4. Site (сделано)

- Модель страницы (header/page/resource/child/section) в `internal/site/model.go`; `Service` в `service.go` строит её через порт `Reader`, объявленный в `site`, не зная о `render`, `server` и файловой системе.
- `Reader` объявлен в `site` (`Resource`, `Children`, `ReadFile`) и проверен соответствием `content.Store`; `Service.ResourcePage` переносит сборку props: карточки, скрытые `.`/`_`, секции `_name`, слаги, ссылки, `ContentPath`, markdown сохраняется как исходные данные в `Resource.Markdown` для `render`.
- Перенесены golden-кейсы текущего `handler`: мета/статика страницы, ссылки, секции и вложенные ресурсы, скрытые ресурсы, перенос ресурсов корня с `_`, `ContentPath` для image/video, ошибка чтения markdown.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./internal/site` — 100% statement, общий `total: (statements) 100.0%`.
- Откат: revert фазы.

### 5. Render (сделано)

- `internal/render/markdown.go` — `MarkdownToHTML` с прежними расширениями и `target="_blank"`; `renderer.go` — `Renderer` и `New(templatesDir)`, парсинг фиксированного списка шаблонов один раз при создании из `TEMPLATES_DIR`.
- Рендер принимает `site.PageData`, конвертирует `Resource.Markdown` в `template.HTML` и передаёт данные в шаблоны; `GetTemplateInstance` с повторным parse и неиспользуемая map `NewRenderer` в новом пакете не воспроизводятся, ошибки парсинга/исполнения возвращаются.
- Проверка/приёмка: HTML полной страницы на реальных шаблонах и golden-подстроки совпадают; 100% statement; тесты успешного парсинга, отсутствующего файла, parse-ошибки и execute-ошибки.
- Откат: revert фазы.

### 6. Imagecache (сделано)

- `internal/imagecache/cache.go`: `Cache` с `New(uploadsDir, cacheDir)`, `ResizedPath` (ресайз `imaging.Fill`, путь `{W}x{H}/{path}`, семафор на 3, `.gif` без ресайза) и `Clear` (удаляет `CACHE_DIR`), ошибки открытия/создания/сохранения пробрасываются как раньше.
- `internal/imagecache/cache_test.go`: no-size/zero/invalid size, cache hit, gif, реальный ресайз с проверкой размеров, ошибки open/mkdir/save, `Clear` успех и ошибка.
- Проверка/приёмка: `go test -race -coverprofile=coverage.out ./internal/imagecache` — 100% statement, общий `total: (statements) 100.0%`.
- Откат: revert фазы.

### 7. Server (сделано)

- `internal/server`: `Server` и `Handler` (mux с `/` + recovery middleware), `processRequest` — resource/static/resize/backup/cache-clear роутинг, `resource.go` (редиректы `.meta/index.link` и `.link`, рендер страницы), `static.go` (uploads static, ресайз, `/static/*` через `content.SafeJoin`), `backup.go`, `cache.go`, `respond.go` (Content-Type и HTML-ответ).
- Логирование panic и ошибок backup переведено на `slog` (`nil` logger заменяется на `slog.Default`), ответы роутов, коды и заголовки сохранены; traversal-пути отклоняются 404.
- `backup` и `cache/clear` перенесены с прежним поведением: 204, zip-заголовки, 500 при ошибке очистки, логирование ошибок backup без изменения ответа.
- Проверка/приёмка: `httptest`-тесты контракта всех роутов, редиректов, Content-Type, 404/500, recovery, traversal и backup-ошибок — зелёные; `go test -race -coverprofile=coverage.out ./internal/server` — 100% statement, общий `total: (statements) 100.0%`.
- Откат: revert фазы.

### 8. Entrypoint (сделано)

- `cmd/owo/main.go`: `config.Load(getenv)`, конструкторы `content.NewStore`, `site.NewService`, `render.New`, `imagecache.New`, `server.New`; `http.Server` с `ReadHeaderTimeout=5s`, `ReadTimeout=30s`, `WriteTimeout=30s`, `IdleTimeout=60s`; graceful shutdown по `SIGINT`/`SIGTERM` с таймаутом `10s`; ошибки старта и shutdown логируются через `slog` и дают exit code 1.
- Тесты `cmd/owo/main_test.go`: успешный wiring с проверкой env→каталоги, адреса, таймаутов и реальных роутов через handler; ошибки конфига/шаблонов; ветки `serve` (listen nil/error/`ErrServerClosed`, shutdown success/error, ошибка listen после shutdown, deadline контекста); дефолтные обёртки `ListenAndServe`/`Shutdown`.
- Проверка/приёмка: `go build ./...`, `go vet ./...`, `go test -race -coverprofile=coverage.out ./cmd/owo` — 100% statement, общий `total: (statements) 100.0%`.
- Откат: revert фазы; старый `cmd/main.go` на месте до фазы 9.

### 9. Удаление старого кода и конфиги деплоя (сделано)

- Удалены старый пакет `internal/*.go` с тестами (`controller`, `handler`, `repository`, `renderer`, `transliterate`, `utils`) и `cmd/main.go` с `cmd/main_test.go`; `.github/workflows/release.yml` не менялся — `go build ./...` уже покрывает `cmd/owo`.
- `Dockerfile`: сборка `./cmd/owo`; исправлена опечатка `PUBLIC_DIR=/var/www/owo/uploads`, заданы `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR` по дефолтным путям образа.
- `docker-compose.yml`: для `air` явно заданы `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR` (совпадают с volume); `.air.toml` собирает `./cmd/owo`. `README.md` и `CLAUDE.md` обновлены под новую структуру, env и команды тестов/сборки.
- Проверка/приёмка: `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile=coverage.out ./...` — свежий прогон зелёный, `total: (statements) 100.0%`.
- Откат: revert фазы; вернуться к коммиту фазы 8 с ещё живым старым кодом.

### 10. Журнал и breaking change (сделано)

- Обновлены `journal/backlog/2026-12-15_architecture-target-structure.md` (статус `done` и итоговая сводка), `journal/planning.md` (пункт закрыт), план отмечен `done`; добавлена запись дневника `journal/diary/2026-12-15_architecture-target-structure.md`.
- Финальный коммит ветки — `refactor(architecture)!: complete target package layout` с телом `BREAKING CHANGE:` (новая структура пакетов, env-контракт и удаление старого пакета `internal` / `cmd/main.go`), чтобы semantic-release при слиянии в `master` выпустил мажорную версию.
- Проверка/приёмка: `git log -1` содержит `BREAKING CHANGE`; ветка `refactor/architecture-target-structure` запушена в `origin`; CI на ветке не запускается (триггер только `master`) — тесты прогнаны локально командой CI (`go vet`, `go build`, `go test -race -coverprofile=coverage.out ./...`).
- Откат: revert/удаление ветки до слияния в `master`; тег не переписывать без согласия владельца.

## Риски и открытые вопросы

- **Сохранение 100% coverage при переносе:** каждый новый пакет обязан иметь тесты на все ветки, включая обработку ошибок `os.Stat`/`ReadDir`/`Glob`/`ParseFiles`, недостижимые через публичный API — использовать тестопригодные хуки/инъекции как в текущем коде (например, `filepathRel`).
- **Safe-resolve путей:** запрет выхода за `PUBLIC_DIR` не должен ломать легитимные транслитерированные пути и ссылки; добавить boundary-кейсы `..`, абсолютные пути, кириллицу и `.meta/index.link`.
- **Шаблоны:** `TEMPLATES_DIR` должен работать и в контейнере (`/var/www/owo/templates`), и в `air` без контейнера (`web/templates`); если `TEMPLATES_DIR` указывает на каталог без файлов, `render.New` должен вернуть понятную ошибку старта, а не падать на запросе. Точный список `.tmpl` сохраняется.
- **Graceful shutdown:** тесты не должны слушать реальный порт; использовать `net.Listener`/подменяемый server как в текущем `cmd/main_test.go`.
- **Breaking change и релиз:** semantic-release на `master` увидит коммит с `!` и выпустит мажорную версию; перед слиянием прогнать CI-эквивалент локально, после релиза проверить прод-образ (остаток из v1.12.2).
- **Открытых вопросов по целевой структуре нет** — имена и дефолты env зафиксированы; изменения поведения `/backup`, `/cache/clear` и Swagger остаются в отдельных backlog-задачах.
