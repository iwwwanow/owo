---
status: open
topics: [openapi, api, gateway, server-modules]
---
# 2026-12-29 — момент перехода на OpenAPI 3.1

Владелец 2026-12-29 согласовал вариант A: в прелюде остаётся текущий генератор `swag`/`generate-openapi.sh` и контрактные тесты, добавляются только маршруты `/admin/extensions` и перегенерируется `docs/public/openapi.json`; перевод gateway и модульного OpenAPI на 3.1 и решение об объединении/моменте генерации — в пункте 14.

Открыто: выбор генератора 3.1, статическая генерация в CI или динамический endpoint, объединение gateway- и module-спеки.

Ссылки: `journal/backlog/2026-12-24_server-modules-runtime.md`, `docs/architecture/server-modules.md`, `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`.
