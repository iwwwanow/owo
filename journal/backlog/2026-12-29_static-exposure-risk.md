---
status: open
topics: [static, security, extensions, config]
---
# 2026-12-29 — риск раскрытия кода и конфигов расширений через ?static

Владелец заметил, что секреты шифруются в `.env.encrypted`, а данные модулей лежат вне uploads, поэтому прямой утечки секретов через `?static` быть не должно. Остаточное раскрытие — исходный код (`index.lua`), метаданные `config.yaml` (permissions/events/params/allowlist/trusted/enabled), комментарии и возможные случайно оставленные секреты в файлах модуля; `?static` только читает файлы и не исполняет код.

Открыто: считать ли раскрытие кода/конфига приемлемым (особенно для приватных локальных модулей) или сделать минимальный запрет `?static` для `index.lua`/`config.yaml`/`.owo.tmp`; где гарантированно лежат `.env.encrypted` и приватные файлы.

Ссылки: `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`, `journal/backlog/2026-12-24_raw-static-access-policy.md`, `journal/backlog/2026-12-24_private-files-and-hiding.md`, `journal/backlog/2026-12-25_secrets-env-encrypted.md`, `journal/backlog/2026-12-29_private-directory-groups.md`.

## Обновление 2026-12-29

- Уточнение: `.env` не должен появляться в uploads; модуль создаёт `.env` в private-зеркале (`<instance>.private/...`), worker шифрует его в `.env.encrypted`. Тогда `?static` раскрывает только код/конфиг модулей, лежащий в uploads, но не секреты.
- Открыто: считать ли раскрытие кода/конфига приемлемым или закрыть минимально; где гарантированно лежат private-файлы и `.env.encrypted`.

## Обновление 2026-12-29 (2)

- Согласован private-оверлей `owo.private/<relative-path>/...` вне uploads для `.env.encrypted`/приватных файлов; `.env` в uploads не создаётся. `?static` остаётся риском раскрытия кода/конфигов модулей в uploads; решение о минимальном запрете или принятии раскрытия ещё открыто.
