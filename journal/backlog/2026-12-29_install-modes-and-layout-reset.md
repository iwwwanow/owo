---
status: open
topics: [install, layout, instances, migration]
---
# 2026-12-29 — отказ от миграции раскладки и режимы установки

Владелец решил не мигрировать старую раскладку: новые инстансы поднимаются заново, uploads переносятся вручную. Поиск по backlog/документации не нашёл записи о двух режимах `owo install master` и `owo install`; найдено только упоминание возможного `owo init master` для self-hosting `owo.domain` (`docs/architecture/extensions.md`, `docs/architecture/services.md`, `journal/backlog/2026-12-24_owo-domain-variants.md`).

Открыто: нужны ли отдельные команды/режимы установки master-инстанса и обычного инстанса, как новая установка сразу создаёт целевую namespaced-раскладку без legacy-миграции и откуда берётся имя `<instance>`.

Ссылки: `journal/plans/2026-12-19.master.owo-backlog-implementation.md`, `journal/backlog/2026-12-22_owo-domain.md`, `journal/backlog/2026-12-24_owo-domain-variants.md`, `journal/backlog/2026-12-24_extension-architecture-design-scope.md`.

## Обновление 2026-12-29

- Режимы уточнены: обычный (без флага) — flat-раскладка `owo.<scope>`, без управления дочерними инстансами/субдоменами и без лимитов; master-режим — та же `owo.<scope>` для самого owo-master плюс управление дочерними инстансами/субдоменами, дочерние раскладки `~/.owo/<instance>.<scope>` на одном уровне с `~/.owo/owo.<scope>` и монтирование `<instance>.<scope>` внутрь namespace как `owo.<scope>`.
- Детали, CLI/API, k3s и открытые вопросы — в `journal/backlog/2026-12-29_master-mode-instances-and-k3s.md`.

## Обновление 2026-12-29 (2)

- Хост-корень выбран `~/.owo`; новый инстанс сразу создаёт целевую flat-раскладку `owo.<scope>` (в master дочерние лежат как `<instance>.<scope>` и монтируются как `owo.<scope>`). `core` обязателен для любого инстанса; нельзя развернуть только gateway/renderer без core.

## Обновление 2026-12-29 (3)

- Внутри контейнера раскладка упрощена до `OWO_ROOT/{uploads,data,keys,extensions,logs,cache,private}` без префикса `owo.`; host-корень `~/.owo`; точное host-имя master/дочерних уточняется.
- CLI-направление: `install.sh` ставит и контейнер, и утилиту `owo` на хост; далее `owo add instance <name> [--services ...]`; распространение через GitHub Packages/Releases и способ связи CLI с master открыты.

## Обновление 2026-12-29 (4)

- Установка на хосте остаётся через shell-скрипт `scripts/install.sh` (`curl | sh`); остальные вопросы по CLI/режимам/master — ближе к реализации.
- Хост-раскладка flat: `~/.owo/owo.<scope>` (master) и `~/.owo/<instance>.<scope>` (дочерние); внутри контейнера `/var/www/owo/<scope>`.
