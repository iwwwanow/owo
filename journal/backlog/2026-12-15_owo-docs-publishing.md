---
status: done
topics: [docs, openapi, hosting]
---
# 2026-12-15 — Публикация документации owo на хосте

Документацию owo лучше публиковать на хосте, а не держать только в репозитории. Сейчас в репозитории нет OpenAPI-спеки и зависимостей/аннотаций OpenAPI; описание API перенесено в `journal/backlog/2026-12-15_api-routes.md`. Решение по OpenAPI и замене этого описания отложено до выбора способа публикации документации на хосте.

Обновление 2026-12-21: публикация — GitHub Pages (`https://iwwwanow.github.io/owo/`), сайт на VitePress из `docs/` (English) + страница API на Redoc из swag-аннотаций; ручные команды развёртывания и инфраструктурный сетап — в `docs/*.md` в репозитории; сборка и деплой — GitHub Actions. План: `journal/plans/2026-12-21_documentation.md`.

Обновление 2026-12-21: задача закрыта по плану `journal/plans/2026-12-21_documentation.md` (ветка `feat/documentation`, дневник `journal/diary/2026-12-21_documentation.md`). Документация переведена на английский и разложена по `docs/guide/` (getting-started, configuration, content/`.meta`, deployment, infrastructure, styling) и `docs/api/` (Redoc + локальный `redoc.standalone.js`, офлайн); `docs/styling-guide.md` пересмотрен по текущим `uiu`/шаблонам и удалён; `README.md` сокращён до введения и команд разработки/сборки. Pages source = GitHub Actions включён владельцем до merge; workflow `.github/workflows/docs.yml` проверяет спеку, тесты и сборку на PR и деплоит сайт при push в `master`.
