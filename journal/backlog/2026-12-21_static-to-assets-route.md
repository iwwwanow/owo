---
status: open
topics: [static, assets, routes]
---
# 2026-12-21 — Переименование маршрута /static/ в /assets/

Маршрут `/static/{path}` отдаёт ассеты приложения из `STATIC_DIR` (`internal/server/server.go`, `internal/server/static.go`), а флаг `?static` отдаёт сырые файлы из `PUBLIC_DIR` с ресайзом изображений, поэтому одинаковые имена путают. Идея — переименовать только URL маршрута ассетов в `/assets/{path}`; флаг `?static`, переменная `STATIC_DIR`, каталог `web/static/`, сабмодуль `web/static/uiu` и Docker-монтирования не меняются. Маршрут используется в шаблонах (`web/templates/fragments/head.fragment.html.tmpl`), импорте CSS (`web/static/css/index.css`), тестах, OpenAPI-спеке/документации и smoke-скрипте. План: `journal/plans/2026-12-21_static-to-assets-route.md`; решение о совместимости старого `/static/` — в плане.
