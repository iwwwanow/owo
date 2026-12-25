---
status: open
topics: [uploads, config, yaml, migration]
---
# 2026-12-24 — uploads-конфиг только в YAML

Тип: идея.

Сейчас корневой uploads-конфиг читается из `config.json`, `config.yaml` или `config.yml` с приоритетом `config.json` > `config.yaml` > `config.yml` (`internal/content/config.go`). Решение владельца 2026-12-24 — стандартизировать конфигурацию owo на YAML и перенести uploads-конфиг на единственный YAML-формат; в текущем коде поддержка JSON/YAML/yml остаётся как есть. Детали миграции и совместимости (что делать с существующими `config.json`, приоритетом и ошибками при нескольких файлах) не согласованы — обсудить ближе к реализации. Согласованные решения по расширениям — `docs/architecture/extensions.md`; общий разбор — `journal/backlog/2026-12-24_extension-architecture-design-scope.md`.
