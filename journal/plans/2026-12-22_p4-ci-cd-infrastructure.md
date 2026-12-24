---
status: done
topics: [ci-cd, infrastructure, installer, ssh, backup]
---
# 2026-12-22 — P4: CI/CD и инфраструктура (актуальные задачи)

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 12)
Итог: journal/backlog/2026-12-24_p4-ci-cd-infrastructure.md; дневник: journal/diary/2026-12-24_p4-ci-cd-infrastructure.md; запуск: journal/runs/2026-12-24_p4-ci-cd-infrastructure.md

## Порядок работ

1. [x] Открытые решения зафиксированы владельцем 2026-12-23 (SSH-ключ, SSH-корень, host keys, bind-mounts, POSIX `sh`/`scripts/install.sh`, `:latest` + пин, идемпотентное обновление); закоммитить план и ссылку в мастер-плане docs-коммитом до рабочих веток; приёмка: решения записаны в план, дерево чистое.
2. [x] Задача 1: доработка SSH в образе — вынести порт и рендер `ForceCommand internal-sftp -d "$PUBLIC_DIR"` в временный конфиг по решению 2026-12-23, не ломая прод с `:ro`-конфигом (iwwwanow 2222, evix 2223); стандартный проброс на хосте — `2222:22`; ветка от свежего `master`; приёмка: `scripts/smoke-container.sh` зелёный, sshd слушает заданный порт, SFTP-корень совпадает с `PUBLIC_DIR`.
3. [x] Задача 2: сохранение host keys — каталог на хосте `./owo/ssh_keys` (решение владельца 2026-12-23), установщик создаёт/монтирует его, не зашивать ключ в образ; приёмка: пересоздание контейнера с тем же каталогом сохраняет fingerprint, без него entrypoint генерирует ключи.
4. [x] Задача 3: uploads backup / bind-mounts — оставить bind-mounts `./owo/uploads` (и `./owo/cache`) в локальном compose/установщике (решение владельца 2026-12-23); прод-инфраструктура и restic отложены; приёмка: `docker compose down` (без `-v`) данные сохраняет, перенос существующей установки не теряет uploads, smoke зелёный.
5. [x] Задача 4: CLI-установщик `curl | sh` — заменить `scripts/owo-init.sh` полноценным установщиком `scripts/install.sh` (POSIX sh; структура, authorized_keys, host keys, compose, pull образа, запуск, идемпотентное обновление); источник SSH-ключа и SSH-правки — по решениям 2026-12-23; приёмка: чистая установка по curl, идемпотентный повторный запуск/обновление, smoke зелёный.
6. [x] Проверки: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` (100% statements), сборка образа и `scripts/smoke-container.sh`; приёмка: всё зелёное.
7. [x] Документация: обновить `docs/guide/getting-started.md`, `docs/guide/configuration.md`, `docs/guide/deployment.md`, `docs/guide/infrastructure.md`, `CLAUDE.md` под новый install/SSH/host keys/bind-mounts; приёмка: документация соответствует поведению.
8. [x] Ревью, merge и push каждой задачи; обновить журнал/backlog/мастер-план; приёмка: CI зелёный, `git status` чистый.

## Цель и приёмка

Цель — закрыть оставшиеся актуальные задачи P4: доработка SSH, сохранение host keys, uploads backup / bind-mounts, CLI-установщик `curl | sh`; остальные старые пункты P4 вынесены владельцем 2026-12-22 в `journal/backlog/2026-12-22_p4-obsolete-items.md` (мастер-план, пункт 24) и не выполняются.

Проверяемые критерии:

- Каждая из четырёх задач выполнена в отдельной ветке от свежего `master`, влита в `master` и запушена; рабочее дерево чистое.
- Для каждой задачи есть проверка: Go-тесты с `total: (statements) 100.0%`, сборка образа и `scripts/smoke-container.sh` зелёные; для инфраструктуры — согласованные изменения в `iwwwanow_infrastructure` (или явная фиксация, что изменений не требуется).
- CLI-установщик: на чистой машине команда установки поднимает инстанс owo, повторный запуск идемпотентен, есть обновление образа, установка создаёт `uploads`, `authorized_keys`, host keys, compose-файл; установщик `scripts/install.sh` на POSIX `sh`, тег `:latest` по умолчанию с пином `OWO_VERSION`/`--version`; источник SSH-ключа — по решению 2026-12-23 (существующий публичный ключ хоста/пользователя, отдельный персональный не обязателен); установщик выдерживает ошибку/повторный запуск и перенос существующей установки `./owo`.
- Host keys: постоянный каталог на хосте `./owo/ssh_keys` (решение владельца 2026-12-23) — пересоздание контейнера с тем же каталогом сохраняет fingerprint, без смонтированных ключей entrypoint генерирует их, ключ не зашит в образ, каталог ключей не перекрывает `/etc/ssh/sshd_config` (монтируются отдельные файлы, как сейчас).
- SSH: при заданном `SSH_PORT` sshd работает на нём; SFTP-корень рендерится из `PUBLIC_DIR` в `ForceCommand internal-sftp -d "$PUBLIC_DIR"` временного конфига (решение 2026-12-23), дефолт без env сохраняет прод-сценарий (read-only `sshd_config` с заданным оператором портом работает как задано: iwwwanow — 2222, evix — 2223), SFTP и ограничения (только pubkey) сохранены; стандартный проброс на хосте — `2222:22` (`SSH_HOST_PORT=2222`).
- Uploads/бэкап: решение владельца 2026-12-23 — оставить bind-mounts (`./owo/uploads`, `./owo/cache`) в локальном compose/установщике; прод-стек `ru-timeweb` и restic не меняются; `docker compose down` без `-v` данные сохраняет, перенос существующей установки не теряет uploads.
- Документация репозитория обновлена (`getting-started.md`, `configuration.md`, `deployment.md`, `infrastructure.md`, `CLAUDE.md`); журнал/backlog/мастер-план актуализированы.

## Контекст и ограничения

- Репозиторий кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, после коммита `a3abe605` синхронизирован с `origin/master`. На момент планирования в рабочем дереве этот план и правка ссылки в мастер-плане (незакоммичены); до создания рабочих веток закоммитить их docs-коммитом (или отдельно решить, в какой ветке держать), чтобы ветка стартовала с чистого дерева. Последний тег — `v2.10.0`.
- Мастер-план: `journal/plans/2026-12-19.master.owo-backlog-implementation.md`, пункт 12 (P4) сужен владельцем 2026-12-22 до четырёх задач: CLI installer `curl | sh`, host keys, доработка SSH, uploads backup / named volumes. Остальные старые пункты P4 (telegram-уведомления, stage, auto-updater, smoke в CI, `scripts.sh`/список образов, flux/k3s/microk8s, «by owwo») — в `journal/backlog/2026-12-22_p4-obsolete-items.md`, пункт 24 мастер-плана, до пересмотра не выполнять. `username.owo.ru` переосмыслен как отдельная фича `owo.domain` (пункт 23).
- Что уже есть в owo:
  - `Dockerfile`: builder `golang:1.24.6`, runtime `alpine:3.22.1` с `git`, `openssh`, `tini`; entrypoint `/sbin/tini -- /entrypoint.sh`; `EXPOSE 22 8080`; env `PORT=8080`, `PUBLIC_DIR=/var/www/owo/uploads`, `STATIC_DIR=/var/www/owo/static`, `CACHE_DIR=/var/www/owo/cache`, `TEMPLATES_DIR=/var/www/owo/templates`; копирует `configs/sshd_config` в `/etc/ssh/sshd_config`.
  - `configs/sshd_config`: `Port 22`, `HostKey /etc/ssh/ssh_host_rsa_key`, `PermitRootLogin yes`, `PasswordAuthentication no`, `PubkeyAuthentication yes`, `AuthorizedKeysFile .ssh/authorized_keys`, `Subsystem sftp /usr/lib/ssh/sftp-server`, `ForceCommand internal-sftp -d /var/www/owo/uploads`.
  - `scripts/docker-entrypoint.sh`: создаёт/чинит `/root/.ssh`, `authorized_keys` 600, если нет `/etc/ssh/ssh_host_*_key` — `ssh-keygen -A`, чинит права; запускает `/usr/sbin/sshd -D` и `/app/server`, супервизит/перезапускает оба процесса, корректно гасит по TERM/INT.
  - `scripts/smoke-container.sh [image]`: уже есть контейнерный smoke (HTTP, статика, SEO, resize, ?api, 404, backup/cache, SFTP put/get, symlink-алиасы, host key persistence, зомби, graceful stop); требует docker/ssh/sftp/ssh-keygen/curl; сейчас запускается вручную.
  - `scripts/owo-init.sh`: только создаёт `./owo/uploads`, `./owo/ssh_keys`, пишет `./owo/authorized_keys` из аргумента-публичного ключа (проверяет префикс `ssh-`, chmod 600), генерирует RSA host key `ssh_host_rsa_key` (4096), печатает `To start: docker-compose up`. Не создаёт compose-файл, не подтягивает образ, не запускает и не обновляет.
  - `docker-compose.image.yml`: image `owo:latest`, bind-mounts `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys`, `./owo/ssh_keys/ssh_host_rsa_key` и `.pub`, ports `8080:8080`, `2222:22`, env `PORT=8080`, `TZ=Europe/Moscow`.
  - `scripts/build-image.sh` — `docker build . --no-cache -t owo`; `scripts/docker-compose-image.sh` — `docker compose -f docker-compose.image.yml up`.
  - Документация: `docs/guide/getting-started.md` (строка 12 — `curl .../scripts/owo-init.sh | sh -s -- 'YOUR_SSH_PUBLIC_KEY'`, строки 20–24 — устаревший пример `docker run -p 3000:3000` при `PORT=8080`), `docs/guide/deployment.md`, `docs/guide/infrastructure.md` описывают текущие образ, compose, `scripts/owo-init.sh`, SSH/SFTP и smoke; `docs/guide/configuration.md` и `CLAUDE.md` содержат env-таблицы; `README.md` короткий (71 строка) — про установку/SSH/env там ничего нет, новый раздел без явной просьбы владельца не добавляем.
  - Сервер `/backup` уже есть: zip-архив uploads, Bearer `ADMIN_TOKEN` (при незаданном env — 404), лимиты `BACKUP_MAX_BYTES` (1 GiB) / `BACKUP_MAX_FILES` (10000), один параллельный архив; `POST /cache/clear`.
- Что уже есть в инфраструктуре (`/home/iwwwanow/Projects/iwwwanow_infrastructure`, без явного разрешения владельца не менять):
  - `stacks/ru-timeweb/owo/compose.yml`: два инстанса owo в `network_mode: host` (`iwwwanow` PORT 8080, `evix` PORT 8081), `init: true`, image `ghcr.io/iwwwanow/owo:1.12.2`, контейнеры `owo-iwwwanow`/`owo-evix`, свои `sshd_config.iwwwanow` (Port 2222) и `sshd_config.evix` (Port 2223) монтируются в `/etc/ssh/sshd_config:ro`, данные — bind-mounts `/srv/owo/<instance>/{uploads,authorized_keys,ssh_keys/...}`.
  - Бэкапы RU: роль `backup_source`, `backup_source_paths: [/srv/owo, /srv/caddy, /srv/headscale, /srv/vaultwarden]`, `backup-export` собирает tar `-C /` по этим путям, restic на десктопе; восстановление owo описано через `/srv/owo` в `docs/ru-timeweb-migration.md`; в прод-compose задан только `PORT`, `ADMIN_TOKEN` не задан (роут `/backup` отдаёт 404); `doco_cd_required_paths` в `ansible/host_vars/ru-timeweb/main.yml` требует `/srv/owo/<inst>/{authorized_keys,ssh_keys/ssh_host_rsa_key,uploads}`.
  - Доставка образов: Renovate + doco-cd (`stacks/ru-timeweb/owo/compose.yml`); это не входит в P4 (вынесено в устаревшие).
- Ограничения: инфраструктурные изменения согласуются владельцем отдельно; решение владельца 2026-12-23 — `iwwwanow_infrastructure` в рамках текущего P4 не трогать (прод остаётся на bind-mounts и restic, отдельная задача потом). Go-покрытие 100% statements — гейт; ветки от свежего `master`, merge без rebase/force push; push в `master` feat/fix запускает semantic-release (docs-only — нет); SSH_AUTH_SOCK для push на desktop-hyper — `/run/user/1000/ssh-agent.socket` (проверено: push прошёл).
- Решения владельца 2026-12-23:
  - host keys — каталог на хосте `./owo/ssh_keys` (как текущая схема), установщик создаёт/монтирует; не baked-in, не `/etc/ssh`-volume.
  - авторизация в стиле YC (веб-вход) и управление `ADMIN_TOKEN` (веб-клиент или CLI-утилита) — решение отложено вместе с админкой/`owo.domain`, см. `journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md`; отдельного логина/passkey/QR в CLI-установщике не делаем.
  - `iwwwanow_infrastructure` сейчас не трогаем — потом отдельно; прод остаётся на bind-mounts/restic.
  - SFTP-корень: рендерить `ForceCommand internal-sftp -d "$PUBLIC_DIR"` в том же временном конфиге, что и `SSH_PORT`; прод с `:ro`-конфигом остаётся как задано оператором.
  - локальный установщик/compose — bind-mounts `./owo/uploads` и `./owo/cache` (named volumes не используем).
  - SSH-ключ: отдельный персональный не обязателен — переиспользовать существующий публичный ключ (можно несколько). Установщик по умолчанию берёт ключи из `/root/.ssh/authorized_keys` хоста (на сервере там уже есть ключ, которым туда заходят), иначе `~/.ssh/*.pub`; также предусмотреть env/файл/`/dev/tty`; позиционный аргумент оставить для совместимости.
  - Установщик: POSIX `sh` (`#!/bin/sh`), файл `scripts/install.sh`, обновление — идемпотентный повторный запуск (pull + пересоздание контейнера с сохранением `uploads`/`authorized_keys`/`ssh_keys`), опционально подкоманда `update` как алиас; ручной вариант `docker compose pull && docker compose up -d` остаётся.
  - Тег образа по умолчанию — `:latest` с возможностью пина (`OWO_VERSION`/`--version`).

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| В P4 выполняются только четыре задачи: CLI installer `curl | sh`, host keys, доработка SSH, uploads backup / named volumes | решение владельца 2026-12-22; остальные пункты признаны устаревшими и вынесены в `journal/backlog/2026-12-22_p4-obsolete-items.md` | делать весь старый список P4; смешивать устаревшие пункты с актуальными |
| Устаревшие пункты P4 — в отдельный backlog на повторный пересмотр (пункт 24 мастер-плана), не выполнять до решения | решение владельца 2026-12-22; сохраняет историю и не теряет пункты | удалить пункты без следа; выполнять сразу |
| Каждая задача — отдельная ветка от свежего `master`, merge и push после завершения | правило мастер-плана; независимый откат и ревью | одна длинная ветка на все четыре задачи |
| `scripts/owo-init.sh` заменяется полноценным CLI-установщиком `scripts/install.sh` на POSIX `sh` с идемпотентной установкой/обновлением (повторный запуск; опционально `update`-алиас) | решение владельца 2026-12-23; текущий скрипт только готовит каталоги и ключи, не поднимает и не обновляет; `sh` есть на dash/busybox/ash, документация вызывает `sh`; имя `install.sh` как у популярных CLI | оставить `owo-init.sh`; bash-only скрипт; отдельная долгоживущая команда обновления |
| Host keys не зашивать в образ; постоянный каталог на хосте `./owo/ssh_keys`, установщик создаёт/монтирует (решение владельца 2026-12-23) | постоянный ключ в образе небезопасен; entrypoint уже умеет генерировать ключи при отсутствии; совпадает с текущей схемой | baked-in host key в образе; генерировать новый ключ при каждом пересоздании; named volume вместо каталога |
| Авторизация в стиле YC и управление `ADMIN_TOKEN` — отложены вместе с админкой/`owo.domain`; отдельного логина/passkey/QR в CLI-установщике нет | решение владельца 2026-12-23; для веб-входа нужен веб-клиент, решать вместе; см. `journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md` | делать отдельную авторизацию CLI сейчас; генерировать `ADMIN_TOKEN` в установщике без решения |
| `iwwwanow_infrastructure` в текущем P4 не трогать | решение владельца 2026-12-23: прод-инфраструктурой займёмся потом отдельно | менять прод bind-mounts/restic в этой итерации |
| SFTP-корень рендерится из `PUBLIC_DIR` в `ForceCommand internal-sftp -d` временного конфига вместе с `SSH_PORT` | решение владельца 2026-12-23: SFTP и веб должны смотреть в один корень; при `:ro`-конфиге прод остаётся как задано оператором | жёстко `/var/www/owo/uploads` при сменном `PUBLIC_DIR` |
| В локальном установщике/compose — bind-mounts `./owo/uploads` и `./owo/cache`, named volumes не используем | решение владельца 2026-12-23; совпадает с `./owo/ssh_keys` и простым бэкапом; инфраструктура отложена | named volumes в локальном установщике; трогать прод bind-mounts |
| Отдельный персональный SSH-ключ не обязателен; установщик переиспользует существующий публичный ключ (`/root/.ssh/authorized_keys` хоста, иначе `~/.ssh/*.pub`; env/файл/`/dev/tty`; позиционный аргумент для совместимости) | решение владельца 2026-12-23; на сервере ключ уже есть в authorized_keys, дублировать пользователю нечего; несколько ключей допустимы | требовать генерацию отдельного ключа на инстанс |
| Тег образа по умолчанию `:latest`, пин через `OWO_VERSION`/`--version` | решение владельца 2026-12-23; как у популярных установщиков, не требует обновлять скрипт на каждый релиз; пин доступен для воспроизводимости | пин по умолчанию (нужно править/релизить скрипт на каждый релиз) |
| После задач обновить журнал, backlog и мастер-план | правило мастер-плана; следующая чистая сессия видит актуальный статус | копить обновления до конца цикла |

## Фазы

### 1. Открытые решения и подготовка

- Открытые решения закрыты владельцем 2026-12-23 (SSH-ключ, SSH env/SFTP-корень, host keys, bind-mounts, POSIX sh/`scripts/install.sh`, `:latest` + пин, идемпотентное обновление, инфраструктура отложена).
- Закоммитить план и ссылку в мастер-плане docs-коммитом (чистое дерево до рабочих веток).
- Проверка/приёмка: решения записаны в план; план и ссылка закоммичены; для каждой задачи определена ветка.
- Откат: не требуется (планирование).

### 2. Доработка SSH в образе

- Ветка от свежего `master` (`git fetch origin`, `git switch -c feat/p4-ssh-config origin/master`).
- Реализовать решение 2026-12-23: вынести порт sshd в env (`SSH_PORT`, дефолт 22) и рендерить `ForceCommand internal-sftp -d "$PUBLIC_DIR"` в том же временном конфиге (`/tmp`, копия `/etc/ssh/sshd_config`); с сохранением текущих ограничений (`PasswordAuthentication no`, pubkey only, host key RSA или согласованный набор). Env применяется только если явно задан; дефолт не меняет поведение; прод с `:ro`-конфигом остаётся как задано оператором (iwwwanow Port 2222, evix Port 2223 — два инстанса в host network). Не перезаписывать `/etc/ssh/sshd_config` (в проде он смонтирован `:ro`) и не перебивать прод-порт: механизм — предпочтительно временный конфиг в `/tmp` (копия `/etc/ssh/sshd_config` с заменой `Port` и `ForceCommand -d`, исходник не трогаем; проверка `sshd -T -f /tmp/...`), т.к. `-o` для многозначных `Port`/`HostKey` дополняет конфиг, а не заменяет (проверить поведение sshd в образе до выбора). Стандартный проброс на хосте — `2222:22`; при смене внутреннего порта маппинг в compose делать шаблоном `"${SSH_HOST_PORT:-2222}:${SSH_PORT:-22}"` (или согласованное правило), обновить `EXPOSE 22` (`Dockerfile:36`) и smoke (`scripts/smoke-container.sh:137–142,283–288` мапит фиксированный `22/tcp`).
- Проверка/приёмка: `gofmt -l cmd internal` пусто; `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` зелёные, `total: (statements) 100.0%`; `docker build -t owo .` и `scripts/smoke-container.sh owo` зелёные; sshd слушает заданный порт, SFTP работает; добавлен smoke-сценарий с read-only `sshd_config` на Port 2222 (как в прод-стеке iwwwanow; evix 2223 — тот же механизм) — `ssh-keyscan -p`/SFTP; стандартный проброс `2222:22`; старый дефолт без env не меняется.
- После проверок влить ветку в `master`, запушить, проверить CI; обновить журнал.
- Откат: revert коммита/merge в `master` и push; тег не переписывать.

### 3. Сохранение host keys

- Ветка от свежего `master` (`feat/p4-host-keys`).
- Решение владельца 2026-12-23: постоянный каталог на хосте `./owo/ssh_keys` (как текущая схема `docker-compose.image.yml`), установщик создаёт каталог и монтирует отдельные файлы ключей в `/etc/ssh/...` (не монтировать каталог/volume на `/etc/ssh`, иначе перекроется `sshd_config`). Текущий entrypoint уже генерирует ключи при отсутствии (`scripts/docker-entrypoint.sh:13–17`), smoke проверяет оба сценария (`scripts/smoke-container.sh:130–162,276–303`); дельта — генерация/создание ключей установщиком один раз, идемпотентность, совместимость с существующей установкой `./owo` без потери fingerprint; прод-конфиг с `:ro`-конфигом на `/etc/ssh/ssh_host_rsa_key` не меняется.
- Проверка/приёмка: пересоздание контейнера с тем же `./owo/ssh_keys` сохраняет fingerprint (`ssh-keyscan`/`known_hosts`), без смонтированных ключей entrypoint генерирует их; существующая установка `./owo` совместима без потери fingerprint; `scripts/smoke-container.sh` зелёный; тесты 100%.
- После проверок влить ветку в `master`, запушить, проверить CI; обновить журнал.
- Откат: revert коммита/merge и push.

### 4. Uploads backup / named volumes

- Ветка от свежего `master` (`feat/p4-named-volumes`) — только owo; `iwwwanow_infrastructure` в текущем P4 не трогаем (решение владельца 2026-12-23: прод-стек и restic остаются как есть, их доработка — потом отдельно).
- Решение владельца 2026-12-23: в локальном установщике/compose оставить bind-mounts `./owo/uploads` и `./owo/cache` (как `./owo/ssh_keys`); named volumes не используем. Прод-стек `ru-timeweb` и restic в текущем P4 не трогаем. Проверить, что `docker-compose.image.yml`/новый установщик сохраняют данные при `docker compose down` без `-v`, перенос существующей установки `./owo` не теряет uploads/authorized_keys/ssh_keys; при необходимости добавить smoke-проверку persistence bind-mounts.
- Проверка/приёмка: `docker compose down` (без `-v`) и повторный запуск сохраняют uploads/authorized_keys/host keys; `scripts/smoke-container.sh` зелёный; документация обновлена; инфраструктура не меняется.
- После проверок влить ветку в `master`, запушить, проверить CI; обновить журнал.
- Откат: revert коммита/merge в owo и push; теги не переписывать.

### 5. CLI-установщик `curl | sh`

- Ветка от свежего `master` (`feat/p4-installer`) после готовности SSH/host keys/bind-mounts.
- Заменить `scripts/owo-init.sh` полноценным установщиком `scripts/install.sh`: POSIX `sh` (`#!/bin/sh`, без bashisms; проверить `dash -n`/`busybox ash` при возможности), встроенный шаблон compose (репозитория при `curl | sh` нет), URL `raw.githubusercontent.com/iwwwanow/owo/master/scripts/install.sh`, тег образа — `:latest` по умолчанию, пин через `OWO_VERSION`/`--version`, создаёт структуру (`uploads`, `cache`, `authorized_keys`, host keys в `./owo/ssh_keys`), подтягивает образ `ghcr.io/iwwwanow/owo`, запускает, поддерживает идемпотентный повторный запуск/обновление (pull + пересоздание контейнера с сохранением данных; опционально подкоманда `update` как алиас).
- Источник SSH-ключа (решение 2026-12-23): отдельный персональный не обязателен; по умолчанию на сервере взять существующие ключи из `/root/.ssh/authorized_keys` хоста (ключ, которым уже заходят на сервер), иначе `~/.ssh/*.pub`; также поддержать env/файл/вопрос через `/dev/tty`; позиционный аргумент оставить для совместимости; несколько ключей допустимы. `authorized_keys` не перезаписывать — дописывать с дедупликацией. Авторизация в стиле YC и `ADMIN_TOKEN` отложены (не в этом P4). Важно: в режиме `curl | sh` stdin занят потоком скрипта, поэтому stdin как канал ключа не использовать (только env, файл, чтение `~/.ssh/*.pub`, вопрос с `/dev/tty`; stdin допустим лишь при запуске сохранённого файла `sh installer.sh`).
- Повторный запуск: `authorized_keys` не перезаписывать (сейчас `scripts/owo-init.sh:43` перезаписывает) — дописывать ключ с проверкой дубликата, сохраняя существующие строки; не запускать `docker compose down -v` на данных пользователя (только с явным подтверждением/предупреждением).
- Учесть ошибку/частичную установку (нет docker/compose, прерванный запуск, безопасные права на ключи) и перенос существующей установки `./owo` от старого `owo-init.sh` без потери данных и fingerprint: обнаружить и перенести `./owo/ssh_keys/ssh_host_rsa_key`, `authorized_keys`, `uploads` в новую схему (или оставить bind-mount), проверить сохранение fingerprint.
- Проверка/приёмка: стенд — одноразовый каталог + уникальное имя compose-проекта и свободные порты с уборкой `down -v` по тестовому проекту (или отдельная ВМ); на чистом стенде установка поднимает owo, HTTP 200 и SFTP/SSH по ключу работают; повторный запуск не ломает данные/добавленные ключи и идемпотентен; обновление образа работает; сценарии ошибки/частичной установки и миграции `./owo` проверены; `scripts/smoke-container.sh` зелёный; тесты 100%; документация обновлена.
- После проверок влить ветку в `master`, запушить, проверить CI; обновить журнал.
- Откат: revert коммита/merge и push; старый `owo-init.sh` остаётся в истории git.

### 6. Проверки, документация, закрытие

- Обновить `docs/guide/getting-started.md`, `docs/guide/configuration.md`, `docs/guide/deployment.md`, `docs/guide/infrastructure.md`, `CLAUDE.md` под итоговое поведение SSH, host keys, volumes и установщика; в `getting-started.md` заменить вызов `owo-init.sh` на `scripts/install.sh` (новый URL) и исправить устаревший пример `docker run -p 3000:3000` (при `PORT=8080`). `README.md` не расширять без явной просьбы владельца.
- Прогнать полный набор: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` (100% statements), `docker build -t owo .`, `scripts/smoke-container.sh owo`, при необходимости `./scripts/generate-openapi.sh` и контрактный тест.
- Влить ветки в `master`, запушить; проверить CI.
- Дополнить backlog/дневник, обновить пункт 12 мастер-плана (отметить подпункты/ссылку на план) и ссылки; при необходимости закрыть/обновить связанные открытые вопросы.
- Проверка/приёмка: CI на `master` зелёный; `git status` чистый; журнал актуален.
- Откат: revert merge-коммитов и push (без force).

## Риски и открытые вопросы

Риски:

- CLI-установщик запускается через `curl | sh`: ошибки в правах, частично созданные файлы и неидемпотентность опасны; нужен безопасный повторный запуск и явная проверка аргументов/окружения.
- Переход на named volumes затрагивает прод-стек `ru-timeweb` с двумя инстансами и restic-бэкапами; без отдельного согласования и проверки восстановления можно потерять данные.
- Host keys: если ключ случайно попадёт в образ или будет генерироваться при каждом старте, клиенты увидят предупреждение о смене fingerprint; baked-in ключ в публичном образе — утечка и небезопасно.
- SSH-конфиг в образе сейчас жёстко на 22, прод подменяет его своими `sshd_config` (iwwwanow 2222, evix 2223); изменения не должны сломать существующий прод-деплой и `ForceCommand internal-sftp`.
- 100% Go coverage и smoke обязательны; изменения entrypoint/SSH без smoke могут дать регрессию (зомби, рестарт процессов, graceful stop).
- Инфраструктурные изменения и ветки owo могут конфликтовать; вносить их отдельно после согласования.

Открытых вопросов нет — все решения зафиксированы владельцем 2026-12-23: host keys — `./owo/ssh_keys`; SFTP-корень рендерится из `PUBLIC_DIR` в временном конфиге вместе с `SSH_PORT`; в локальном установщике/compose — bind-mounts `./owo/uploads` и `./owo/cache`; SSH-ключ переиспользуется существующий (`/root/.ssh/authorized_keys` хоста, иначе `~/.ssh/*.pub`, env/файл/`/dev/tty`, позиционный аргумент для совместимости); авторизация в стиле YC и `ADMIN_TOKEN` — отложены к админке/`owo.domain` (`journal/backlog/2026-12-23_yc-style-auth-and-admin-token.md`); `iwwwanow_infrastructure` в текущем P4 не трогаем; установщик — POSIX `sh`, `scripts/install.sh`, `:latest` по умолчанию + пин `OWO_VERSION`/`--version`, обновление идемпотентным повторным запуском (опционально `update`-алиас).

## Ревью 2026-12-22

- Раунд 1: приняты разведение открытых решений и вариантов приёмки, безопасный механизм SSH-env для прод-`:ro`-конфига на 2222/2223, конкретика host keys (не монтировать `/etc/ssh`), зависимости `/srv/owo`/`doco_cd_required_paths`/restic, `getting-started.md` и `CLAUDE.md`, заметка про нечистое дерево и merge/push по задачам.
- Раунд 2: приняты несовместимость stdin с `curl | sh`, исправление факта про README (не расширять без просьбы), temp-конфиг для `SSH_PORT` (аддитивность `-o`), путь `HostKey` при `:ro`-конфиге, шаблон маппинга порта и третий smoke-сценарий, сохранение `authorized_keys` при повторном запуске, стенд установщика, путь `_data`/один способ бэкапа, миграция старого `./owo`.
- Отклонено: `-o` как замена `Port`/`HostKey` (аддитивно, заменено на temp-конфиг); добавление раздела в README (правило не расширять документацию без просьбы); stdin как канал ключа в `curl | sh` (занят скриптом).
- Вердикт: готов (2 раунда, блокеров нет; остались открытые вопросы владельцу).
