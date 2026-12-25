---
status: open
topics: [auth, identity, permissions, backlog, low-priority]
---
# 2026-12-24 — авторизация, роли и права (низкий приоритет)

Тип: мысль; отдельная заметка с самым низким приоритетом.

Владелец считает общую модель identity/прав преждевременной и перебором для текущего этапа; вынести в отдельный бэклог и решать позже, когда появится реальный потребитель (админка, `owo.domain`, приватные роуты модулей). В объём заметки входят: вход в админку/платформу в стиле YC (ранее `journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md`), роли/токены API, публичные и приватные роуты серверных модулей, секреты модулей и управление `ADMIN_TOKEN` для существующих `/backup` и `/cache/clear` (сейчас токен задаётся env; управление через веб отложено). Не блокирует core, скрипты, серверные модули и `owo.domain`; связано с `journal/backlog/2026-12-24_admin-panel-boundaries.md`, `journal/backlog/2026-12-24_owo-domain-variants.md`, `journal/backlog/2026-12-24_extension-security-and-limits.md`.
