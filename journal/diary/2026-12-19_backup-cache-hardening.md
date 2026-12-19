---
status: done
topics: [security, backup, cache, http]
---
# 2026-12-19 — hardening /backup и /cache/clear

## Что сделано

- Ветка `fix/backup-cache-hardening` от свежего `origin/master` (`9f96f3fe`); в ней план `journal/plans/2026-12-19_backup-cache-hardening.md` и ссылка на него в пункте 2 мастер-плана.
- `internal/config`: добавлены `AdminToken` (`ADMIN_TOKEN`, пусто по умолчанию — роуты отключены), `BackupMaxBytes` (`BACKUP_MAX_BYTES`, default `1073741824`), `BackupMaxFiles` (`BACKUP_MAX_FILES`, default `10000`); положительные целые проверяются fail-fast (как `PORT`); поля прокинуты через `cmd/owo/main.go` в `server.New`.
- `internal/server`: порядок проверок на `/backup` и `/cache/clear` — 404 при пустом `AdminToken` (любой метод), 405 с `Allow` на неверный метод (`GET /backup`, `POST /cache/clear`; `HEAD /backup` тоже 405), 401 с `WWW-Authenticate: Bearer` при отсутствии/неверном заголовке; сравнение sha256-хэшей через `subtle.ConstantTimeCompare`, токен не логируется.
- `internal/server/backup.go`: в начале обработчика `http.ResponseController.SetWriteDeadline` на 10 минут (ошибка проверяется через `errors.Is(err, http.ErrNotSupported)` и игнорируется), затем проверка одного активного архива (`atomic.Bool`, второй запрос — 429, сброс через `defer`), предварительный обход uploads (`filepath.Walk`/Lstat, список файлов, суммарный размер и число файлов), 413 при превышении `BACKUP_MAX_BYTES`/`BACKUP_MAX_FILES`, 500 при ошибке обхода, затем заголовки `application/zip`/`Content-Disposition` и потоковая запись zip по собранному списку; ошибка стриминга (включая dangling symlink) логируется при сохранённом 200.
- `internal/imagecache`: `Clear()` очищает содержимое `CACHE_DIR` по одной записи через `os.RemoveAll` с последующим `MkdirAll` при отсутствии каталога (возвращает ошибки); `POST /cache/clear` отдаёт 204, каталог после очистки существует и пуст, ошибка — 500.
- `scripts/smoke-container.sh`: контейнер A запускается с тестовым `ADMIN_TOKEN`, проверяет `/backup` без токена (401) и с токеном (200, непустой zip), `/cache/clear` без токена (401) и с токеном (204), затем `docker exec` проверяет, что `/var/www/owo/cache` существует и пуст.
- `README.md` и `CLAUDE.md`: добавлены env `ADMIN_TOKEN`, `BACKUP_MAX_BYTES`, `BACKUP_MAX_FILES` и статусы/авторизация `/backup` и `/cache/clear`.

## Решения и причины

- Bearer-вариант A и лимиты 1 GiB / 10000 / один параллельный архив — решения владельца 2026-12-19; инфраструктура не трогалась.
- `Clear()` чистит содержимое `CACHE_DIR`, а не удаляет корень через `os.RemoveAll`: в контейнере `CACHE_DIR` — bind-mount, `RemoveAll` корня возвращает `EBUSY` и 500 (выявилось на smoke). Результат приёмки тот же — существующий пустой каталог.
- `writeBackupEntry` открывает файл до `zw.Create`, чтобы ошибка открытия (dangling symlink) не портила zip-поток; запись идёт по заранее собранному списку без повторного обхода.
- `filepathRel` остался подменяемым для теста ошибки `Rel`; лимиты считаются по несжатому размеру из Lstat.

## Проверки

- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `coverage.out` удалён.
- `bash -n scripts/smoke-container.sh` — зелёный; `docker build -t owo .` и `./scripts/smoke-container.sh owo:latest` — `container smoke passed`.
- Ревью диффа `code-reviewer` — блокеров нет; исправлены логирование ошибки `zw.Close()` и root-независимость тестов `Clear` (подмена `removeAll` и dangling symlink); symlink-размер по Lstat и TOCTOU pre-walk — принятые риски плана.

## Подводные камни

- Примонтированный `CACHE_DIR` в контейнере нельзя удалить целиком: `os.RemoveAll(cacheDir)` даёт `EBUSY`, поэтому очистка идёт по содержимому.
- В тестах `httptest.ResponseRecorder` не поддерживает `SetWriteDeadline` (`http.ErrNotSupported`), ветки успешного дедлайна и прочей ошибки покрыты кастомными `ResponseWriter`.
- Ошибка `MkdirAll` в `Clear` воспроизводится dangling symlink на месте `CACHE_DIR` (ReadDir даёт `ENOENT`, MkdirAll — `EEXIST`), ошибка удаления — подменой `removeAll`; тесты не зависят от root.

## Остаток

- `iwwwanow_infrastructure` не менялась: в проде остаётся `ghcr.io/iwwwanow/owo:1.12.0` без защиты; выкат 2.x с `ADMIN_TOKEN`/лимитами — отдельная инфраструктурная задача (ручной бамп, env в compose, при необходимости Caddy).
- Пункты 3–12 мастер-плана не начаты; smoke всё ещё не подключён к CI (пункт 12).
