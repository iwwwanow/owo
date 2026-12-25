---
status: open
topics: [extensions, versioning, timestamp, hash, registry]
---
# 2026-12-24 — версия и `@timestamp` для расширений (предложения)

Тип: мысль; решение владелец примет ближе к реализации.

Единица расширения — директория в uploads с точкой входа `index.js` (client) или `index.lua` (server), путь определяет идентичность и URL; `version` хранится в `config.yaml`/реестре. Предложение: установленная копия — иммутабельная директория с версией `@<timestamp>-<sha256-8>` (либо git-тег/commit), потому что один `@timestamp` не защищает от подмены содержимого; для cache-busting в URL клиента использовать `?v=<hash>`, а вариант `/dir@<timestamp>/index.js` потребует разбора суффикса в роуте и определения источника timestamp (mtime директории/файла). Это предложения, а не утверждённое решение. Связано: `docs/architecture/extensions.md`, `journal/backlog/2026-12-24_extension-api-versioning.md`, `journal/backlog/2026-12-24_extension-architecture-design-scope.md`; идея ревизий в каталоге установки — `journal/backlog/2026-12-25_extension-versioned-install-dirs.md`.
