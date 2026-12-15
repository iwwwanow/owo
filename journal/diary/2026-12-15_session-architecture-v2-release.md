---
status: done
topics: [architecture, go, refactor, release, ci, docker]
---
# 2026-12-15 — архитектурный рефакторинг, релиз v2.0.0 и итоги сессии

## Что сделано

- Репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, `origin/master` на `79afcced`, рабочее дерево чистое. Последние коммиты: `79afcced docs(journal): record v2.0.0 release and image smoke`, `e0fc214a refactor(architecture)!: complete target package layout`, `e742c349 docs(journal): record architecture refactor completion`.
- План `journal/plans/2026-12-15_architecture-target-structure.md` — `status: done`, все шаги 1–10 выполнены. Backlog `journal/backlog/2026-12-15_architecture-target-structure.md` — `status: done`, итог реализации и релиза записан. Отдельные записи `journal/diary/2026-12-15_architecture-target-structure.md` и `journal/diary/2026-12-15_release-v2-0-0.md` существуют; подробности — в них.
- Ветка `refactor/architecture-target-structure` от `master` `23388525` (после v1.12.2): код разложен по целевой структуре `cmd/owo/main.go` + `internal/{config,content,site,render,imagecache,server}`; старые `internal/*.go` с тестами и `cmd/main.go`/`cmd/main_test.go` удалены.
- `internal/config`: `Load(getenv)` читает `PORT`, `PUBLIC_DIR`, `STATIC_DIR`, `CACHE_DIR`, `TEMPLATES_DIR` один раз; дефолты `PORT=3000`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`; порт валидируется 1–65535. `internal/content`, `internal/site`, `internal/render`, `internal/imagecache`, `internal/server` и wiring в `cmd/owo/main.go` — подробности в `journal/diary/2026-12-15_architecture-target-structure.md`.
- `Dockerfile`: сборка `./cmd/owo`; опечатка `PUBLIC_DIR=/var/www/owwo/shared` исправлена на `/var/www/owo/uploads`; добавлены `STATIC_DIR`/`CACHE_DIR`/`TEMPLATES_DIR`. `docker-compose.yml`, `.air.toml`, `README.md`, `CLAUDE.md` обновлены под новую структуру/env; для локального запуска без контейнера нужен `TEMPLATES_DIR=web/templates`.
- Ветка влита fast-forward в `master` (`23388525..e0fc214a`) и запушена в `origin/master`. Финальный коммит ветки — `e0fc214a refactor(architecture)!: complete target package layout` с `BREAKING CHANGE:`.
- CI run `49616724928`: `Test` success (22s), `Release` success (38s), `Build and Push Docker Image` success (2m52s). semantic-release выпустил `v2.0.0`: тег `v2.0.0` на `e0fc214a`, GitHub Release — 2026-12-15T18:36:27Z (`https://github.com/iwwwanow/owo/releases/tag/v2.0.0`). Docker-образ `ghcr.io/iwwwanow/owo:2.0.0` и `:latest` (multi-platform `linux/amd64,linux/arm64`), digest `sha256:917372e97cc411296654f35757bf1722dee223a1494af0a0e80c3b89a41ef67f`.
- Локальный smoke скачанного прод-образа из GHCR: pull с временным `DOCKER_CONFIG` и токеном `gh auth token`, digest совпал; контейнер запущен с `test/uploads` на `/var/www/owo/uploads` и `127.0.0.1:18080`; `GET /` — 200 `text/html` (в body есть карточка), `GET /static/css/index.css` — 200 `text/css`, `GET /with-meta-directory/2.jpg?static` — 200 `image/jpeg`, `?static&width=20&height=20` — 200 `image/jpeg`, `GET /backup` — 200 `application/zip` (архив содержит upload), `POST /cache/clear` — 204. Контейнер и временный auth-каталог удалены. Удалённая прод-площадка/сервер отдельно не проверялись.
- Журнальные заметки и дневник релиза запушены коммитом `79afcced docs(journal): record v2.0.0 release and image smoke`; docs CI run `49617847286`: `Test` success (26s), `Release` success (26s), Docker skipped (новой версии нет).

## Решения и причины

- Go-идиомы (согласовано): пакеты по ответственности, интерфейсы у вызывающего (`site.Reader`), ручной wiring в `main`; TS-церемонию `composition`/баррелей не переносили.
- `site` не импортирует `render` (согласовано): `site` отдаёт модель, `render` конвертирует markdown и рендерит шаблоны.
- Контракт валидных роутов/ответов v1.12.2 сохранён; отклонение traversal/absolute путей через `content.SafeJoin` — усиление безопасности, для невалидных запросов 404 (согласовано).
- Шаблоны парсятся один раз при старте; ошибка шаблонов — ошибка старта (согласовано).
- Major-релиз через `!`/`BREAKING CHANGE`; после релиза — docs-only коммит без force push (согласовано).
- Авторизация/лимиты `/backup` и `/cache/clear`, Swagger — отдельные backlog-задачи, не часть рефакторинга (согласовано).

## Проверки

- `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%` по всем пакетам и `cmd/owo`.
- `.github/workflows/release.yml` не менялся: job `test` гейтит release/docker по vet/build/race/100% coverage.
- CI runs `49616724928` и `49617847286` — зелёные, как выше.
- Локальный smoke прод-образа — успешно; digest при pull совпал с опубликованным.

## Подводные камни

- Go coverage считает statements в package-level var с func literal, поэтому дефолтные `ListenAndServe`/`Shutdown` вынесены в именованные функции и покрыты тестами (иначе `cmd/owo` 94.3%).
- Старые тесты `internal` держали до фазы 9, иначе падало покрытие.
- Анонимный `docker buildx imagetools inspect` для приватного GHCR вернул `not found`, понадобился временный `DOCKER_CONFIG`.
- Первый curl к стартующему контейнеру получил `Connection reset by peer`, помог цикл ожидания.
- Docs-only push штатно запускает CI без релиза и docker.

## Остаток

- Задачи `journal/backlog/2026-12-15_backup-cache-hardening.md` (авторизация и лимиты `/backup` и `/cache/clear`, средняя сложность) и `journal/backlog/2026-12-15_swagger-api-docs.md` (Swagger/OpenAPI, средняя сложность) остаются в backlog, не начаты — следующие итерации.
- Ветка `refactor/architecture-target-structure` остаётся на `origin` (не удалялась).
- Удалённая прод-площадка отдельно не проверялась.
