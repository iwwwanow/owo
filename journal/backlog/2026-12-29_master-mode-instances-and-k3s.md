---
status: open
topics: [master, instances, k3s, install, cli, api, layout]
---
# 2026-12-29 — два режима установки, owo-master и дочерние инстансы в k3s

- Два режима установки: обычный (без флага) — flat-раскладка `owo.<scope>` внутри инстанса, без управления дочерними инстансами/субдоменами и без лимитов на раскладку; master-режим — та же `owo.<scope>` раскладка для самого owo-master, плюс управление дочерними инстансами и субдоменами.
- owo-master — такой же инстанс, как дочерние; на него распространяются те же лимиты. В обоих режимах на хосте должен быть виден один процесс `owo` в `docker ps`; в master-режиме внутри `owo` работает k3s-кластер, instance = namespace с ограничениями по диску и памяти. Админка есть и у master, и у инстанса, permissions разные.
- Хостовая раскладка master-режима: `~/.owo/owo.<scope>` (master) и `~/.owo/<instance>.<scope>` (дочерние инстансы) на одном уровне FS; при запуске namespace/контейнера дочернего инстанса `<instance>.<scope>` монтируется внутрь как `owo.<scope>` (включая `<instance>.keys` → `owo.keys`). Точный корень (`~/.owo` vs `OWO_ROOT`) и маппинг всех scope открыты.
- Управление дочерними инстансами: CLI `owo add instance <name>` (обсуждается вариант `owo add instance <name> [--services core,gateway,renderer,worker]`, по умолчанию все; возможно неполное развёртывание, например только gateway или renderer) и HTTP API для будущей админки (предложение `POST /api/instances`, `GET /api/instances`; интерфейс открыт).
- В master-режиме лимиты per-instance, включая сам owo-master; в обычном режиме лимитов на раскладку нет (в том числе 500 MiB для `owo.extensions` — только master-режим). Глобальные квоты/ресурсы namespace обсуждаются отдельно.

Открыто: k3s внутри контейнера/вложенный runtime, точный хост-корень и mount-маппинг, точные имена команд/CLI/API и их ответы, зависимости неполного набора сервисов, удаление/обновление инстансов, субдомены, разделение permissions, раздача/расшифровка ключей дочерним инстансам, лимиты namespace, имя команды установки (`scripts/install.sh` vs будущие `owo init`/`owo install`).

Ссылки: `journal/plans/2026-12-29_extensions-prelude-contract-layer.md`, `journal/backlog/2026-12-29_install-modes-and-layout-reset.md`, `journal/backlog/2026-12-29_extension-revision-layout-and-limit.md`, `journal/backlog/2026-12-29_keys-and-secret-levels.md`, `journal/backlog/2026-12-24_owo-domain-variants.md`, `docs/architecture/services.md`, `docs/architecture/extensions.md`.

## Обновление 2026-12-29

- Хост-корень выбран `~/.owo`: `~/.owo/owo.<scope>` (master) и `~/.owo/<instance>.<scope>` (дочерние) на одном уровне. Маппинг: сервисы master читают `~/.owo/owo.<scope>` как `owo.<scope>`; дочерний namespace получает каждый `<instance>.<scope>` смонтированным как `owo.<scope>` (например `<instance>.keys` → `owo.keys`, `<instance>.uploads` → `owo.uploads`). Точный mount-root внутри контейнера (`/var/www/owo` или иной) и видимость всех `<instance>.*` из master открыты.
- k3s/k8s: Go-клиент k8s API (client-go / k3s API) можно использовать для управления namespace/pod/ресурсами, но сам клиент не запускает кластер; нужен прототип запуска k3s/лёгкого распределения внутри одного контейнера `owo` с нужными привилегиями/cgroup/сетью.
- Для частичного развёртывания: `core` обязателен для любого инстанса, нельзя запустить только gateway или renderer без core; неполный набор допустим только как подмножество с core (какие ещё сервисы можно опускать — открыто).
- Открыто: точный контейнерный root и маппинг, k3s в контейнере/привилегии, CLI/API контракт (`owo add instance <name>`, `--services`, API), удаление/обновление инстансов, субдомены, permissions, раздача ключей.

## Обновление 2026-12-29 (2)

- Маппинг внутри контейнера упрощён: вместо `/var/www/owo/owo.uploads` и т.п. — flat-подкаталоги под корнем: `/var/www/owo/uploads`, `/var/www/owo/data`, `/var/www/owo/keys`, `/var/www/owo/extensions`, `/var/www/owo/logs`, `/var/www/owo/cache`, `/var/www/owo/private` (без префикса `owo.`; убрать дублирование `owo`). На хосте корень `~/.owo`; точное хост-имя для master/дочерних (`~/.owo/<scope>` + `~/.owo/<instance>/<scope>` vs `~/.owo/owo.<scope>`/`<instance>.<scope>`) нужно подтвердить.
- Для k3s можно использовать `k3s` CLI для управления системой/кластером; Go-клиент k8s API — для интеграции, но реальный k3s/агент и привилегии всё равно нужны; прототип открыт.
- CLI-распространение: первый запуск через `curl | sh scripts/install.sh` должен поставить контейнер и утилиту `owo` в систему (например, GitHub Releases/Packages — открыто), дальнейшее управление — из терминала командами `owo add instance <name> [--services ...]`; как CLI на хосте общается с master (API/gRPC/socket) — открыто.
- `owo add instance <name> [--services ...]` выглядит достоверно; связи сервисов и обязательность `core` вынесены в `journal/backlog/2026-12-29_service-dependencies-depends-on.md`.

## Обновление 2026-12-29 (3)

- Хост-именование оставляем flat: `~/.owo/owo.<scope>` для master и `~/.owo/<instance>.<scope>` для дочерних на одном уровне; внутри контейнера — flat-подкаталоги `/var/www/owo/<scope>` без `owo.`-префикса; дочерние `<instance>.<scope>` монтируются в namespace как `/var/www/owo/<scope>`.
- Установка на хосте остаётся через shell-скрипт `scripts/install.sh` (`curl | sh`); распространение и подключение CLI `owo` к master, а также команда `owo add instance` детализируются ближе к реализации.
