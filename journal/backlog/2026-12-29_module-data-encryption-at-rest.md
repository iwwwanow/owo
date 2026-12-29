---
status: open
topics: [modules, sqlite, encryption, security]
---
# Шифрование данных серверных модулей at rest (отложено)

Решение владельца Q4 2026-12-29 при запуске пункта 14: шифрование `data/<scope>/module.db` откладывается. Сейчас модульные SQLite-файлы хранятся plaintext (WAL, хостовые миграции, CRUD через `owo.db`), поэтому модуль не должен получать секреты в данные, а группа `data` в `/backup` содержит их в открытом виде (архив защищён только Bearer/TLS). Шифруется только `.env.encrypted` (`private/<scope>/.env.encrypted`, AES-256-GCM, ключ `keys/secrets.key`).

Что нужно решить позже: схема шифрования SQLite (например SQLCipher или шифрование payload/файла), область ключа (инстанс/модуль, envelope из `keys/`), миграция существующих `module.db`, совместимость `VACUUM INTO` в бэкапах, поведение при неверном/отсутствующем ключе (fail-closed), ротация. Связано: `journal/backlog/2026-12-24_extension-security-and-limits.md`, `journal/backlog/2026-12-29_keys-and-secret-levels.md`, `journal/backlog/2026-12-29_master-key-at-rest-critical-risk.md`, `journal/backlog/2026-12-25_backup-core-streaming-keys.md`; план `journal/plans/2026-12-29_server-modules-runtime.md`, запуск `journal/runs/2026-12-29_server-modules-runtime.md`.
