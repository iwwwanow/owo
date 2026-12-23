---
status: open
topics: [docs, cli, site]
---
# 2026-12-23 — CLI-утилита owo для сборки markdown в статический HTML-сайт

Сделать CLI-утилиту `owo`, которая собирает markdown-файлы в статический HTML-сайт по аналогии с VitePress. Под «CLI-утилитой» имеется в виду формат поставки/вызова вроде `npx`-пакета либо `curl`-скрипта (`sh`); конкретный интерфейс и формат — открытый вопрос, продумать при планировании. Открытый вопрос также: заменить ли этой утилитой VitePress в собственной документации owo или это самостоятельный инструмент. Сейчас документация owo в `docs/` собирается VitePress 1.6.4 (скрипты `docs:dev`, `docs:build`, `docs:preview` в корневом `package.json`, конфиг `docs/.vitepress/config.mts`, публикация на GitHub Pages), а markdown уже рендерится в HTML самим owo (`internal/render`, `MarkdownToHTML`); подробности публикации и API-документации — `journal/backlog/2026-12-15_owo-docs-publishing.md`, `journal/backlog/2026-12-15_swagger-api-docs.md`.
