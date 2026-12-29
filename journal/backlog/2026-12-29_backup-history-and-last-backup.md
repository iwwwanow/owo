---
status: open
topics: [backup, history, metadata, idea]
---
# 2026-12-29 — метаданные и история бэкапов (last_backup_at)

Идея — показывать в индексе `/backup` дату последнего успешного бэкапа и, возможно, историю бэкапов по группам. Для этого нужно где-то хранить состояние (файл/таблицу в `owo.data` или отдельное хранилище), определить срок хранения и формат. В текущую итерацию не входит.

Ссылки: `journal/backlog/2026-12-29_backup-endpoints-interfaces.md`, `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`.
