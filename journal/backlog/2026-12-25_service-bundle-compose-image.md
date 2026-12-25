---
status: open
topics: [docker, compose, image, services, packaging]
---
# 2026-12-25 — образ с вложенным docker-compose для всех сервисов

Тип: идея (владелец, 2026-12-25).

Владелец предложил фичу: собранный образ owo с вложенным docker-compose, описывающим сетап всех сервисов (api, renderer, worker и т.д.), чтобы из одного артефакта можно было разворачивать полный набор сервисов. Открытые вопросы: как compose извлекается/запускается, один общий образ или отдельные образы сервисов, связь с установщиком и `owo.domain`.

Связано: `journal/backlog/2026-12-25_worker-service-boundaries.md`, `journal/backlog/2026-12-24_fs-scanner-and-queue-service.md`.
