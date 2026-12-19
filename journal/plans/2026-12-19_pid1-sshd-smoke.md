---
status: done
topics: [docker, sshd, sftp, stability]
---
# 2026-12-19 — PID 1, sshd и smoke SSH/SFTP

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 1)

## Порядок работ

1. [x] Создать ветку от свежего `master` — `git fetch origin && git switch -c fix/pid1-sshd-smoke origin/master`; приёмка: ветка от `origin/master`, в рабочем дереве только правки пункта 1.
2. [x] Добавить `tini` как PID 1 образа и убрать встроенный пароль root — `docker build -t owo .`; приёмка: PID 1 контейнера — `tini`, `root:root` в образе не задаётся.
3. [x] Переписать entrypoint в супервизор sshd и сервера с корректным завершением — `sh -n scripts/docker-entrypoint.sh`; приёмка: упавший sshd или сервер перезапускается, SIGTERM останавливает оба процесса.
4. [x] Решить вопрос `init: true` в compose и не трогать инфраструктуру — `rg -n 'init:' docker-compose*.yml`; приёмка: в compose репозитория `init: true` нет, `iwwwanow_infrastructure` не изменён.
5. [x] Добавить контейнерный smoke-скрипт — `bash -n scripts/smoke-container.sh`; приёмка: скрипт проверяет HTTP, SSH/SFTP по ключу, host keys, зомби и перезапуск, создаёт и удаляет временные ключи/каталоги.
6. [x] Прогнать Go-проверки и сборку образа — `go vet ./... && go build ./... && go test -race -coverprofile=coverage.out ./... && docker build -t owo .`; приёмка: всё зелёное, `total: (statements) 100.0%`.
7. [x] Прогнать smoke образа — `./scripts/smoke-container.sh owo:latest`; приёмка: все проверки smoke зелёные, тестовые контейнеры и временные файлы удалены.
8. [ ] Обновить журнал, влить ветку в `master` и запушить — `git status`; приёмка: backlog и дневник обновлены, ссылка на план в мастер-плане есть, `origin/master` актуален, CI зелёный.

## Цель и приёмка

- PID 1 контейнера — `tini` (пакет Alpine `tini`), осиротевшие процессы и зомби `sshd`/`sftp-server` подбираются, лимит pids не выедается.
- `scripts/docker-entrypoint.sh` — супервизор: запускает `/usr/sbin/sshd -D` и `/app/server`, перезапускает упавший процесс (логика генерации host keys и подготовки `authorized_keys` сохраняется), корректно обрабатывает `TERM`/`INT`: останавливает оба процесса и выходит; `tini` пробрасывает сигналы и подбирает зомби.
- Решение по `init: true`: в образе `tini` как PID 1; в `docker-compose.yml` и `docker-compose.image.yml` `init: true` не добавляется — образ самодостаточен для `docker run`/compose/оркестраторов, двойной init не нужен; репозиторий `iwwwanow_infrastructure` не меняется.
- SSH/SFTP smoke по ключу: ed25519-ключ пользователя через `authorized_keys`, вход по ключу (без пароля); загрузка `put` и скачивание `get` файла через `sftp` в `/var/www/owo/uploads`, содержимое совпадает; RSA host key генерируется при отсутствии (`ssh-keygen -A`) и сохраняется при пересоздании контейнера с примонтированными `ssh_host_rsa_key`/`.pub` (как в `docker-compose.image.yml`); HTTP smoke (`/`, `/static/css/index.css`, ресайз `?static&width=...&height=...`, `/backup`) зелёный; после серии подключений и осиротевших процессов нет процессов в состоянии Z; после kill sshd и сервера оба перезапускаются, SSH/SFTP и HTTP снова работают; `docker stop` завершает контейнер без KILL.
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — `total: (statements) 100.0%`; `docker build -t owo .`; `./scripts/smoke-container.sh owo:latest` — зелёные.
- Ветка `fix/pid1-sshd-smoke` от свежего `master`; после merge в `master` и push CI зелёный (`Test`, `Release`, `Build and Push Docker Image` для нового патч-релиза), рабочее дерево чистое, `origin/master` актуален.

## Контекст и ограничения

- Репозиторий кода: `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master`, HEAD и `origin/master` на `c1e22b29` (`docs(journal): add backlog master plan and retire planning checklist`) после шага 0; на начало сессии рабочее дерево было чистым, сейчас в нём не закоммичены новый план и ссылка на него в пункте 1 мастер-плана; последний тег `v2.0.0` на `e0fc214a`.
- Проблема из `journal/backlog/2026-10-14_zombie-sshd-pid-limit.md`: в прод-контейнерах накопилось ~1095 зомби `sshd-auth`, `pids.current` упёрся в `pids.max` 1107; причина — `scripts/docker-entrypoint.sh` запускает `sshd -D &`, затем `exec /app/server`, PID 1 становится Go-сервер, который не подбирает осиротевших детей; падение sshd в фоне никто не замечает и не перезапускает.
- Текущее состояние: `Dockerfile` на `alpine:3.22.1`, ставит `git`, `openssh`, `ENTRYPOINT ["/entrypoint.sh"]`, `tini` нет; есть `echo "root:root" | chpasswd`; `scripts/docker-entrypoint.sh` делает подготовку `/root/.ssh`/`authorized_keys`, `ssh-keygen -A` при отсутствии host keys, затем `sshd -D &` и `exec /app/server`.
- `configs/sshd_config`: `HostKey /etc/ssh/ssh_host_rsa_key`, `PermitRootLogin yes`, `PasswordAuthentication no`, `PubkeyAuthentication yes`, `AuthorizedKeysFile .ssh/authorized_keys`, `ForceCommand internal-sftp -d /var/www/owo/uploads`; поэтому smoke проверяет файлы через `sftp` (не интерактивный shell).
- `docker-compose.yml` содержит только dev-сервис `air` (сервис `owo` закомментирован) и `init: true` не содержит; `docker-compose.image.yml` монтирует `uploads`, `cache`, `authorized_keys`, `ssh_host_rsa_key` и `.pub`, тоже без `init: true`. В обоих compose-файлах репозитория `init: true` сейчас нет. В инфраструктурном стеке `iwwwanow_infrastructure/stacks/ru-timeweb/owo/compose.yml` по backlog-заметке есть `init: true`; инфраструктуру без явного разрешения владельца не трогаем.
- Проверено в `alpine:3.22.1`: `apk add --no-cache tini` ставит `/sbin/tini` версии 0.19.0; BusyBox v1.37.0 ash поддерживает `wait -n` (проверено `sh -c "sleep 0.1 & wait -n"` → 0), но `wait -n` не возвращает PID завершившегося процесса — его нужно определять по `kill -0`; `ps -o pid,stat,comm` в BusyBox показывает состояние процесса (проверено). На desktop-hyper есть docker 29.8.2, OpenSSH 10.2p1 (`ssh`, `scp`, `sftp`, `ssh-keygen`), `curl`, `nc`, `gh` (авторизован `iwwwanow`).
- Go-код не меняется: задача только в Dockerfile/скриптах; Go-гейт покрытия 100% statement сохраняется, shell-скрипты проверяются `sh -n`/`bash -n` и контейнерным smoke.
- CI `.github/workflows/release.yml`: push в `master` запускает `Test` (vet, build, race-тесты, проверка `total: (statements) 100.0%`), затем `Release` (semantic-release) и `Build and Push Docker Image` только при новом релизе; контейнерного smoke в CI сейчас нет — добавление smoke в CI/CD относится к пункту 12 мастер-плана (P4), не к этому пункту; скрипт smoke готовится как переиспользуемый задел для P4.
- Границы: не менять поведение SSH-авторизации кроме удаления встроенного пароля root; не добавлять installer/CLI (P4); не менять `?static` и роуты; не переписывать старые датированные планы; не трогать `iwwwanow_infrastructure`; не делать rebase/force push.
- Правила git: ветка от свежего `master`; при уходе `master` вперёд вливать `origin/master` merge-ом; merge в `master` и push после завершения; неинтерактивным git на desktop-hyper может требоваться `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`.
- Журнал: в ветке обновить `journal/backlog/2026-10-14_zombie-sshd-pid-limit.md` (итог/ссылки), создать дневник `journal/diary/2026-12-19_pid1-sshd-smoke.md`, в мастер-план в пункт 1 добавить ссылку `План: journal/plans/2026-12-19_pid1-sshd-smoke.md`.

## Решения и обоснования

| Решение | Почему | Отклонённые варианты |
| --- | --- | --- |
| `tini` в образе как PID 1 (`apk add tini`, `ENTRYPOINT ["/sbin/tini", "--", "/entrypoint.sh"]`) | образ самодостаточен для `docker run`, compose и других оркестраторов; `tini` подбирает осиротевшие процессы и пробрасывает сигналы | только `init: true` в compose (не работает для `docker run`, требует правок compose/инфраструктуры); добавлять и `tini`, и `init: true` (двойной init) |
| `init: true` в `docker-compose.yml` и `docker-compose.image.yml` не добавлять | `tini` уже PID 1 в образе, репозиторные compose сейчас без `init: true`, двойной init не нужен | добавлять `init: true` в оба compose; менять инфраструктурный стек |
| Супервизор в `scripts/docker-entrypoint.sh` на shell с `wait -n` | минимум зависимостей; контролирует sshd и сервер, перезапускает упавший; сохраняет текущую подготовку host keys/authorized_keys; BusyBox ash 1.37 в Alpine 3.22.1 поддерживает `wait -n` | supervisord/s6 (лишний пакет и сложность); оставить `sshd -D &` + `exec server` (текущий баг); отдельный Go-супервизор (лишний код и покрытие) |
| Перезапускать упавший sshd/сервер с задержкой 1 секунда, контейнер не ронять | приёмка требует контроль/перезапуск; задержка гасит busy-loop при постоянном падении; остановка по `TERM`/`INT` корректна | контейнер выходит при падении любого процесса (нет перезапуска, хуже доступность) |
| Убрать `echo "root:root" \| chpasswd` из Dockerfile | пароль не используется (`PasswordAuthentication no`, вход по ключу), захардкоженный секрет не должен быть в образе | оставить как есть (секрет в образе) |
| Отдельный `scripts/smoke-container.sh` с временными ключами и каталогами в `mktemp -d` и cleanup по `trap` | повторяемая локальная приёмка и переиспользование в P4 CI; секреты/ключи не попадают в репозиторий и образ | ручные команды без скрипта (неповторяемо); класть ключи/authorized_keys в репо (секреты); включать smoke в `release.yml` сейчас (это P4 и меняет CI релиза) |
| Smoke через `sftp` batch, проверка host key по known_hosts/отпечатку, регенерация host key в контейнере без монтирования и пересоздание контейнера с примонтированными ключами | `ForceCommand internal-sftp`, поэтому проверяются реальные upload/download; host keys проверяются в сценарии `docker-compose.image.yml` и при отсутствии ключей | только `ssh` без `sftp` (не проверяет файлы); проверка только внутри контейнера (не проверяет сеть и авторизацию по ключу) |
| Не менять Go-код и не снижать coverage | задача только контейнер и скрипты; новых Go-веток нет | переносить супервизор на Go (расширение области, нужны тесты и покрытие) |
| Ветка `fix/pid1-sshd-smoke`, коммит типа `fix(docker): ...`, merge в `master` и push | правило мастер-плана; semantic-release выпустит патч-релиз и соберёт образ; опубликованная история не переписывается | force push/rebase; оставлять изменение без релизного коммита |

## Фазы

### 1. Ветка и подготовка
- `git fetch origin`; убедиться, что `origin/master` на `c1e22b29`, рабочее дерево содержит только файлы плана и правку ссылки в мастер-плане; создать ветку `fix/pid1-sshd-smoke` от `origin/master`; план и ссылка остаются в ветке.
- Проверка: `git merge-base --is-ancestor origin/master HEAD`; `git status`.
- Откат: `git switch master && git branch -D fix/pid1-sshd-smoke` (локально, пока ветка не запушена).

### 2. Dockerfile: tini и удаление root-пароля
- В `Dockerfile` в `apk add --no-cache` добавить `tini`, убрать `echo "root:root" | chpasswd`, поставить `ENTRYPOINT ["/sbin/tini", "--", "/entrypoint.sh"]`.
- Проверка: `docker build -t owo .`; `grep -n 'root:root' Dockerfile` пусто; запуск контейнера в smoke подтверждает `/proc/1/comm` = `tini`.
- Откат: revert правки `Dockerfile`/пересборка образа.

### 3. Entrypoint-супервизор
- Переписать `scripts/docker-entrypoint.sh`: сохранить подготовку `/root/.ssh`, `authorized_keys`, генерацию host keys `ssh-keygen -A` при отсутствии и `chmod`; запускать `/usr/sbin/sshd -D` и `/app/server` фоново; цикл: `wait -n || true`, затем по сохранённым PID через `kill -0` в условном контексте (`if ! kill -0 ...`) определить завершившийся процесс (ash `wait -n` не возвращает PID) и перезапустить только его с задержкой 1 секунда в foreground `sleep 1` (не фоном, иначе `wait -n` может подобрать sleep), логируя событие в stderr; `set -eu` не должен падать на ненулевом статусе `wait -n`; trap `TERM`/`INT` выставляет флаг остановки, отправляет `TERM` обоим, ждёт завершения не дольше ~9 секунд (меньше 10-секундного таймаута `docker stop`), при необходимости добивает `kill -9` и сразу делает `exit 0`, чтобы прерывание `wait -n` сигналом не вернуло управление в цикл и не перезапустило остановленные процессы.
- Проверка: `sh -n scripts/docker-entrypoint.sh`; в smoke: kill sshd → после поллинга готовности SSH/SFTP работает с новым sshd; kill server → после поллинга готовности HTTP снова отвечает; `docker stop` завершает контейнер без KILL.
- Откат: revert правки `scripts/docker-entrypoint.sh`.

### 4. Compose и инфраструктура
- Зафиксировать решение: `init: true` не добавлять в `docker-compose.yml` и `docker-compose.image.yml`; файлы не менять; `iwwwanow_infrastructure` не трогать. В дневнике отметить, что существующий `init: true` в инфраструктурном стеке станет избыточным после выката образа и убирается отдельной согласованной задачей.
- Проверка: `rg -n 'init:' docker-compose*.yml` пусто; `git diff -- docker-compose.yml docker-compose.image.yml` пусто.
- Откат: не требуется (изменений нет).

### 5. Smoke-скрипт
- Создать исполняемый `scripts/smoke-container.sh` (`#!/usr/bin/env bash`, `set -euo pipefail`), аргумент — образ (по умолчанию `owo:latest`), проверка наличия `docker`, `ssh`, `sftp`, `ssh-keygen`, `curl`; `WORK=$(mktemp -d)` и `trap` очистки тестовых контейнеров и `$WORK` (включая `EXIT`/`INT`/`TERM`).
- Сценарий smoke: сгенерировать ed25519-ключ клиента и `authorized_keys`; подготовить временные `uploads` (с примером изображения из `test/uploads` для HTTP-ресайза) и `cache`; контейнер A без смонтированных host keys (проверить `/proc/1/comm` = `tini`, автогенерацию `/etc/ssh/ssh_host_rsa_key(.pub)`, HTTP `/`, `/static/css/index.css`, ресайз `?static&width=20&height=20`, `/backup`); скопировать сгенерированные host keys из A; проверить отсутствие зомби после серии SFTP-подключений и явно созданного осиротевшего процесса (`docker exec "$c" sh -c 'sleep 0.2 &'`, затем пауза не меньше 1 секунды и проверка `ps -o pid,stat,comm` / `/proc` на отсутствие состояния `Z`); проверить перезапуск: kill sshd и kill server, после каждого убийства поллить готовность (явный цикл `curl` с `--retry-connrefused` или без него; SSH-порт через `ssh-keyscan -p`) и убедиться, что сервис снова работает с новым PID; пересоздать контейнер B с примонтированными `ssh_host_rsa_key`/`.pub` (как в `docker-compose.image.yml`) и убедиться, что host key совпадает с A; подключиться по ключу с `StrictHostKeyChecking=yes` и `known_hosts` с записью формата `[127.0.0.1]:<ssh-port> <keytype> <base64-key>` (порт динамический), выполнить `sftp` batch `put` и `get` в `/var/www/owo/uploads` и сверить содержимое; остановить контейнеры (`docker stop`), убедиться, что они и временные файлы удалены.
- Проверка: `bash -n scripts/smoke-container.sh`; `./scripts/smoke-container.sh owo:latest` — exit 0; `docker ps -a` без контейнеров smoke; временный каталог удалён.
- Откат: удалить скрипт (revert коммита); контейнерное поведение он не меняет.

### 6. Проверки и приёмка
- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...`, проверить `go tool cover -func=coverage.out | tail -1` — `total: (statements) 100.0%`.
- `docker build -t owo .`; `sh -n scripts/docker-entrypoint.sh`; `bash -n scripts/smoke-container.sh`; `./scripts/smoke-container.sh owo:latest`.
- Убедиться: тестовых контейнеров и временных файлов нет, `git status` содержит только ожидаемые файлы.
- Откат: revert коммита/merge в `master` и push; при необходимости пересобрать образ из revert; теги не переписывать.

### 7. Журнал, merge, push, CI
- Обновить `journal/backlog/2026-10-14_zombie-sshd-pid-limit.md`: добавить датированную заметку об исправлении со ссылкой на план и дневник.
- Создать `journal/diary/2026-12-19_pid1-sshd-smoke.md` (frontmatter `status: done`, `topics: [docker, sshd, sftp, ci]`): что сделано, решения, результаты проверок и smoke, коммиты/merge, статус CI, замечание про `init: true` в инфраструктуре и вынесенный в P4 CI smoke.
- В мастер-плане ссылка `План: journal/plans/2026-12-19_pid1-sshd-smoke.md` в пункте 1 уже внесена при создании дочернего плана; проверить её наличие и не дублировать, остальные пункты не переписывать.
- Закоммитить изменения, влить ветку в `master` (`git merge --no-ff fix/pid1-sshd-smoke`), запушить `master` с `SSH_AUTH_SOCK=/run/user/1000/openssh_agent`; проверить `git status` и `origin/master`; дождаться зелёного CI (`gh run list --branch master --limit 1`, `gh run watch`), включая `Test`, `Release` и `Build and Push Docker Image`, если semantic-release выпустил патч-релиз.
- Приёмка: `origin/master` содержит merge, рабочее дерево чистое, CI зелёный.
- Откат: `git revert` merge/коммита в `master` и push; теги не переписываются.

## Риски и открытые вопросы

- При постоянном падении процесса супервизор перезапускает его каждую секунду и контейнер остаётся запущенным; смотреть логи, при необходимости позже добавить ограничение попыток (вне этой задачи).
- `wait -n` проверен в Alpine 3.22.1/BusyBox 1.37; если поведение изменится, запасной вариант — цикл `kill -0` + `sleep 1`.
- Smoke использует динамические порты Docker и `trap` очистки, чтобы не конфликтовать с локальными сервисами и не оставлять контейнеры при ошибке.
- Секреты и ключи не коммитятся и не попадают в образ: всё генерируется во временном каталоге и удаляется.
- Существующий `init: true` в `iwwwanow_infrastructure/stacks/ru-timeweb/owo/compose.yml` не трогаем; после выката образа с `tini` он избыточен, но не мешает; удаление — отдельной согласованной инфраструктурной задачей.
- Открытых вопросов владельца по пункту 1 нет: решение по `init: true` принято (tini в образе, compose не меняем), удаление неиспользуемого пароля root — в рамках чистки sshd/Dockerfile.

## Ревью 2026-12-19

Раунд 1: приняты правки — в фазе 3 явно определять завершившийся процесс через `kill -0` после `wait -n` (ash не возвращает PID), trap обязан сразу завершать скрипт, чтобы сигнал не перезапустил остановленные процессы; исправлено описание рабочего дерева в контексте; в smoke добавлены явный сценарий осиротевшего процесса, поллинг готовности HTTP/SSH после kill, формат `known_hosts` для динамического порта и prerequisite `nc`; отмечено, что ссылка в мастер-плане уже внесена. Отклонённых пунктов нет. Вердикт: готов с правками (блокер по супервизору закрыт в фазе 3).

Раунд 2: блокеров нет, план подтверждён; приняты уточнения формулировок — foreground `sleep 1`, таймаут ожидания в trap и `kill -0` в условном контексте, `--retry-connrefused`/цикл в поллинге и пауза ≥1 с для проверки осиротевшего процесса. Вердикт: готов.

После code-review: prerequisite `nc` убран из smoke (не используется, готовность проверяется `ssh-keyscan`/циклом `curl`), добавлен trap на `INT`/`TERM`; длительность `docker stop` проверена — ~1.15 с, exit code 0.
