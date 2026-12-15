---
status: open
topics: [security, backup, cache]
---
# 2026-12-15 — Доступ и лимиты для /backup и /cache/clear

Служебные роуты `/backup` и `/cache/clear` вынесены в отдельную задачу: сейчас они доступны без авторизации, `/backup` отдаёт zip всего uploads без ограничений, а `POST /cache/clear` делает `os.RemoveAll(CacheDir)` и не пересоздаёт каталог. В рефакторинге архитектуры их поведение не меняется — роуты только переносятся в `internal/server/backup.go` и `internal/server/cache.go`. В отдельной задаче решаем авторизацию, лимиты и семантику очистки кэша; до этого текущие ответы (204 и архив без пересоздания кэша) остаются как есть. Связано: `journal/backlog/2026-12-15_architecture-target-structure.md`, `journal/backlog/2026-12-15_api-routes.md`.
