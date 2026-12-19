---
status: done
topics: [security, backup, cache]
---
# 2026-12-15 — Доступ и лимиты для /backup и /cache/clear

Служебные роуты `/backup` и `/cache/clear` вынесены в отдельную задачу: сейчас они доступны без авторизации, `/backup` отдаёт zip всего uploads без ограничений, а `POST /cache/clear` делает `os.RemoveAll(CacheDir)` и не пересоздаёт каталог. В рефакторинге архитектуры их поведение не меняется — роуты только переносятся в `internal/server/backup.go` и `internal/server/cache.go`. В отдельной задаче решаем авторизацию, лимиты и семантику очистки кэша; до этого текущие ответы (204 и архив без пересоздания кэша) остаются как есть. Связано: `journal/backlog/2026-12-15_architecture-target-structure.md`, `journal/backlog/2026-12-15_api-routes.md`.

Обновление 2026-12-19: задача закрыта по плану `journal/plans/2026-12-19_backup-cache-hardening.md` (ветка `fix/backup-cache-hardening`, дневник `journal/diary/2026-12-19_backup-cache-hardening.md`). Роуты `/backup` и `/cache/clear` закрыты Bearer-токеном `ADMIN_TOKEN` (404 без env, 405 на неверный метод, 401 без/с неверным токеном), `/backup` получил предобход и лимиты `BACKUP_MAX_BYTES`/`BACKUP_MAX_FILES` (413), один активный архив (429) и продление `WriteTimeout` на время ответа; `POST /cache/clear` возвращает 204 и оставляет `CACHE_DIR` существующим пустым (очистка содержимого вместо `RemoveAll` корня из-за bind-mount `EBUSY`). `iwwwanow_infrastructure` не менялась: в проде остаётся `1.12.0` без защиты до отдельной инфраструктурной задачи.
