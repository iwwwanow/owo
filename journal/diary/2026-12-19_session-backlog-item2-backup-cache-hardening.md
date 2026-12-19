---
status: done
topics: [session, backlog, security, backup, cache, http, ci, release]
---
# 2026-12-19 — сессия: пункт 2 backlog (hardening /backup и /cache/clear)

## Что сделано

- В начале сессии: репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master` на `9f96f3fe` (`origin/master` тот же), рабочее дерево с незакоммиченными планом `journal/plans/2026-12-19_backup-cache-hardening.md` и ссылкой в `journal/plans/2026-12-19.master.owo-backlog-implementation.md`; план прошёл 2 раунда ревью, ответы владельца внесены, открытых вопросов нет. В конце основной работы: `master` на `e4743761`, рабочее дерево чистое.
- Создана ветка `fix/backup-cache-hardening` от свежего `origin/master`. Коммиты: `1ef59a2e docs(journal): add backup and cache hardening plan`, `1a30c7d3 feat(server): harden backup and cache clear endpoints`, `7f4ac7ce docs(journal): record backup cache hardening`. Merge в `master` — `e4743761 Merge branch 'fix/backup-cache-hardening'` (fast-forward не использовался, `--no-ff`); локальная ветка удалена; push в `origin master` выполнен.
- Изменения: `internal/config` — `AdminToken` (`ADMIN_TOKEN`), `BackupMaxBytes` (`BACKUP_MAX_BYTES`, default `1073741824`), `BackupMaxFiles` (`BACKUP_MAX_FILES`, default `10000`) с fail-fast проверкой положительных целых; прокинуты через `cmd/owo/main.go` в `server.New`. Роуты `/backup` и `/cache/clear` идут через `handleAdminRoute`: 404 при пустом `ADMIN_TOKEN` → 405 с `Allow` (только `GET /backup`, `HEAD /backup` — 405; только `POST /cache/clear`) → 401 с `WWW-Authenticate: Bearer`; сравнение sha256 через `subtle.ConstantTimeCompare`. `/backup`: `SetWriteDeadline` 10 мин через `http.ResponseController` до pre-walk, `errors.Is(err, http.ErrNotSupported)` игнорируется; один активный архив (`atomic.Bool` + `CompareAndSwap`, второй — 429, сброс через `defer`); pre-walk `filepath.Walk`/`Lstat` собирает файлы и размеры, 413 при превышении лимитов, 500 при ошибке обхода, заголовки `application/zip` + `Content-Disposition`, потоковая запись zip по собранному списку, ошибки стриминга логируются при сохранённом 200, ошибка `zw.Close` логируется. `internal/imagecache` `Clear` очищает содержимое каталога и создаёт кэш-каталог при отсутствии, возвращает ошибки; `POST /cache/clear` — 204, каталог существует и пуст, ошибка — 500. `scripts/smoke-container.sh` задаёт тестовый `ADMIN_TOKEN`, проверяет `/backup` 401 без токена и 200 непустой zip с токеном, `/cache/clear` 401/204 и существование/пустоту кэш-каталога в контейнере. `README.md` и `CLAUDE.md` документируют новые env и статусы роутов.
- Журнал и backlog обновлены: план `2026-12-19_backup-cache-hardening.md` — `status: done`, все 9 шагов `[x]`; `journal/backlog/2026-12-15_backup-cache-hardening.md` — `status: done` с датированным обновлением; мастер-план: пункт 2 с ссылкой на план, чекбокс оставлен `[ ]` (блок правит родитель). Подробности реализации — `journal/diary/2026-12-19_backup-cache-hardening.md`, здесь они не пересказываются.

## Решения и причины

- Решения владельца 2026-12-19: вариант A — общий Bearer `ADMIN_TOKEN`; 404 при неустановленном env; `HEAD /backup` — 405; лимиты 1 GiB / 10000; один параллельный архив; `iwwwanow_infrastructure` не трогать (прод остаётся на 1.12.0 до отдельной инфраструктурной задачи).
- `Clear` чистит содержимое `CACHE_DIR`, а не `os.RemoveAll(cacheDir)`: `CACHE_DIR` — bind-mount в контейнере/smoke, `RemoveAll` корня монтирования даёт `EBUSY` → 500; приёмка та же — каталог существует и пуст.
- `writeBackupEntry` открывает файл до `zw.Create`, чтобы ошибка dangling symlink не портила zip-поток.
- Тесты оставлены root-независимыми: подменяемая `removeAll` и dangling symlink на месте кэш-каталога вместо `chmod`.
- Отклонённые альтернативы (из плана): HTTP Basic auth, ограничение только Caddy, отдельные токены, разрешение `HEAD`, молчаливые дефолты при невалидном env, буферизация архива в памяти/временном файле, поднятие глобального `WriteTimeout`.

## Проверки

- `bash -n scripts/smoke-container.sh`; `go vet ./...`; `go build ./...`; `go test -race -coverprofile=coverage.out ./...` — все пакеты зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `docker build -t owo .` — зелёный; `./scripts/smoke-container.sh owo:latest` — `container smoke passed` (tini PID 1, ключи, HTTP включая backup/cache auth/clear, SFTP, рестарты, graceful stop, сохранность host key).
- Ревью `code-reviewer`: блокеров нет; исправлены логирование ошибки `zw.Close` и root-независимость тестов `Clear`; symlink/TOCTOU приняты как риски плана.
- CI: GitHub Actions run `50494651104` на `e4743761` — `Test`, `Release`, `Build and Push Docker Image` success; semantic-release выпустил `v2.1.0` (`gh release list`), образ запушен в GHCR. Локальные git-теги могут не показывать `v2.1.0` до fetch.

## Подводные камни

- Примонтированный `CACHE_DIR` нельзя `RemoveAll`'ить целиком: `EBUSY` на корне монтирования.
- `httptest.ResponseRecorder` не поддерживает `SetWriteDeadline` (`http.ErrNotSupported`); ветки успешного дедлайна и прочей ошибки нужны кастомные `ResponseWriter`.
- Гейт 100% покрытия требует закрывать error-ветки; `failWriter` покрывает ошибки записи/закрытия zip.
- Smoke использует тестовый токен, а не продовый секрет.
- Принятые остаточные риски (не баги по плану): размеры symlink считаются по `Lstat` (приближённо), TOCTOU между pre-walk и стримингом (лимиты advisory), параллельный ресайз во время очистки кэша может оставить один файл или дать изолированный 500 ресайзу (самовосстановление следующим запросом). Всё согласовано планом/владельцем; открытых вопросов нет.

## Остаток

- Пункты 3–12 мастер-плана не начаты; следующий — пункт 3 P0 (стили owo через uiu, дочерний план + отдельная ветка).
- `iwwwanow_infrastructure` не менялась: прод по-прежнему на `ghcr.io/iwwwanow/owo:1.12.0` без защиты; выкат 2.x требует отдельной инфраструктурной задачи (ручной бамп мимо renovate-лимита `<2`, `ADMIN_TOKEN` в compose, при необходимости Caddy). Существующий `init: true` в инфра-compose от пункта 1 по-прежнему избыточен.
- Контейнерный smoke всё ещё не подключён к CI (пункт 12).
