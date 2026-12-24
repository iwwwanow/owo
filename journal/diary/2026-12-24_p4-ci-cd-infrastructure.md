---
status: done
topics: [ci-cd, infrastructure, installer, ssh, backup, session]
---
# 2026-12-24 — P4: CI/CD и инфраструктура (SSH, host keys, bind-mounts, установщик)

## Что сделано

- Запуск `start-plan` по `journal/plans/2026-12-22_p4-ci-cd-infrastructure.md` (пункт 12 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md`); запись прогона `journal/runs/2026-12-24_p4-ci-cd-infrastructure.md`. Режим force, владелец одобрил 2026-12-24 все 4 задачи P4, локальный Docker-стенд, коммиты и push; ожидание 4 ч, limit 6 ч (deadline 2026-12-25T01:53:36+03:00). `iwwwanow_infrastructure` не менялся по решению владельца 2026-12-23.
- Репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`, работа на master и четырёх feature-ветках от свежего master; финальный коммит `f963d82a`, тег `v2.13.0`, запушено в `origin/master`.
- Задача 1 SSH (ветка `feat/p4-ssh-config`, коммиты `b09c5e8b` + `932b053d`, merge `d65f5fb0`): `scripts/docker-entrypoint.sh` рендерит `/tmp/owo_sshd_config` из `/etc/ssh/sshd_config` с `ForceCommand internal-sftp -d "$PUBLIC_DIR"` и заменяет `Port` только при заданном `SSH_PORT`; исходный конфиг не трогается, поэтому production read-only конфиг (`Port 2222`/`2223`) работает; `docker-compose.image.yml` маппит `"${SSH_HOST_PORT:-2222}:${SSH_PORT:-22}"`; smoke покрывает default, `SSH_PORT=2222` и read-only `sshd_config` с `Port 2222` + кастомным `PUBLIC_DIR`.
- Задача 2 host keys (ветка `feat/p4-host-keys`, коммит `3692962a`, merge `57d700c7`): существующее поведение уже соответствовало решению (RSA 4096 в `./owo/ssh_keys`, индивидуальные монтирования, fallback entrypoint `ssh-keygen -A`); добавлен smoke-сценарий для существующей раскладки `./owo/ssh_keys` с read-only `sshd_config` и кастомным `PUBLIC_DIR`; генерация при отсутствии и сохранение fingerprint при пересоздании покрыты контейнерами A/B.
- Задача 3 bind-mounts (ветка `feat/p4-named-volumes`, коммит `c63159d5`, merge `5aafeff0`): smoke поднимает временный compose-проект с bind-mounts `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys`, `./owo/ssh_keys/...`, загружает файлы по SFTP, делает `docker compose down` без `-v` и `up -d`, проверяет файл по HTTP и SFTP; данные и host keys сохраняются. Production-инфраструктура не тронута.
- Задача 4 установщик (ветка `feat/p4-installer`, коммиты `68d36a85`, `16db728e`, `fb6dc425`, `a2499df0`, `777845af`, `4658877e`; влит `origin/master` в ветку `47824d28`; финальный merge `f963d82a`): добавлен POSIX `sh` `scripts/install.sh`, удалён `scripts/owo-init.sh`. Создаёт `./owo/{uploads,cache,authorized_keys,ssh_keys}`, managed `./docker-compose.yml` (маркер `# Managed by owo installer`), тянет `ghcr.io/iwwwanow/owo:<tag>` и запускает `docker compose up -d`; поддерживает `update` и идемпотентный повтор; тег `latest` по умолчанию, пин `OWO_VERSION`/`--version`, `OWO_IMAGE` (репозиторий), `OWO_SKIP_PULL=1`; порты `HTTP_HOST_PORT` (8080), `SSH_HOST_PORT` (2222), `SSH_PORT` (22); источники ключей — позиционные key/file, `SSH_PUBLIC_KEY`, `SSH_PUBLIC_KEY_FILE`, существующий `./owo/authorized_keys`, хостовый `/root/.ssh/authorized_keys`, `~/.ssh/*.pub`, prompt с `/dev/tty`; ключи дописываются с дедупом, не перезаписываются; комментарии в `authorized_keys` игнорируются; RSA host key генерируется один раз (4096) и сохраняется; не-managed `docker-compose.yml` отклоняется; существующая раскладка `./owo` переиспользуется на месте. В `docker-compose.image.yml` добавлен `SSH_PORT=${SSH_PORT:-22}` в environment. Документация обновлена: `docs/guide/getting-started.md`, `configuration.md`, `deployment.md`, `infrastructure.md`, `CLAUDE.md`.
- Ревью `code-reviewer`: замечания исправлены (закомментированные ключи не считаются активными; `add_file_lenient` пропускает нечитаемые файлы; `OWO_IMAGE` отклоняет `@`-digest; host pub пишется через временный файл; `SSH_PORT` проброшен в image compose). Оставлено low-замечание: SSH-порт опубликован на `0.0.0.0` (как было в старом compose; переменная `host_ip` не добавлялась).
- Параллельная работа: `feat/static-to-assets-route` (пункт 22 мастер-плана, тег `v2.12.0`) завершена в другом worktree/сессии, пока шёл P4; `origin/master` влит в `feat/p4-installer` (`47824d28`) без конфликтов; финальный master `f963d82a` её включает.

## Решения и причины

- SSHD-конфиг рендерится в `/tmp`, исходный не меняется — иначе ломался бы production read-only конфиг.
- Существующее поведение host keys оставлено без переписывания, добавлен только недостающий smoke-сценарий.
- Bind-mounts проверены временным compose-проектом, а не именованными volumes — production mount-точки не менялись.
- Установщик — POSIX `sh`, managed compose с маркером, отказ от не-managed файла, дедуп ключей без перезаписи, идемпотентный rerun/`update`.

## Проверки

- После вливания `origin/master`: `sh -n` и `busybox sh -n scripts/install.sh`; `gofmt -l cmd internal` пустой; `go vet ./...`; `go build ./...`; `go test -race -coverprofile coverage` — `total: (statements) 100.0%`; `SSH_PORT=2222 docker compose -f docker-compose.image.yml config` показывает `environment SSH_PORT=2222` и target `2222`; `docker build -t owo .`; `scripts/smoke-container.sh owo` пройден (включая новые SSH/read-only/`PUBLIC_DIR`, существующий `./owo` host key, compose persistence).
- Стенд установщика: (1) чистая установка через pipe (`curl|sh` эквивалент, stdin занят) с `SSH_PUBLIC_KEY` env и реальным pull `ghcr.io/iwwwanow/owo:latest` — HTTP 200, SSH/SFTP key-auth upload/download, host key сгенерирован; (2) чистая установка + `update --version pinned` с локально собранным образом (`OWO_IMAGE=owo OWO_SKIP_PULL=1`) — HTTP/SFTP работают, rerun/update дедупят ключи, дописывают второй ключ, сохраняют uploads и host fingerprint, образ `owo:pinned` пересоздан; (3) миграция с существующей раскладки `./owo` (pre-existing uploads, `authorized_keys`, RSA 4096 host key) — ключи переиспользуются, uploads/fingerprint сохранены, HTTP/SFTP работают; (4) ошибки отклоняются до старта: не-managed `docker-compose.yml`, невалидный SSH-ключ, невалидный `--version`, отсутствие ключа без tty; сценарий с закомментированным ключом проверен (comment-only файл не засчитывается; явный ключ дописывается при совпадающем комментарии).
- CI: на `f963d82a` GitHub Actions Docs success, Release workflow success (Test, Release, Build and Push Docker Image jobs success), semantic-release создал тег `v2.13.0`. `git status` чист после merge/push до финального journal-коммита.

## Подводные камни

- Non-root rerun после старта контейнера падает с понятной ошибкой владения, потому что entrypoint chown'ит bind-mounted `authorized_keys` в `root:root` (StrictModes); usage предполагает root/sudo; задокументировано.
- `OWO_SKIP_PULL` — тестовый/офлайн-хелпер; локальные тесты образов использовали `OWO_IMAGE`/`OWO_SKIP_PULL`.
- SSH публикуется на всех интерфейсах, как в старом compose.

## Остаток

- Причина остановки: success; блокирующих открытых вопросов нет. P4 закрыт: план status done, пункт 12 мастер-плана закрыт, run record done, итоговая заметка `journal/backlog/2026-12-24_p4-ci-cd-infrastructure.md`.
- Прочие пункты мастер-плана 13–24 ждут решений владельца/будущих итераций; пункт 9 — владельца; пункт 22 done параллельно; пункт 24 — obsolete P4 items ждут ревью владельца.
- Точка продолжения: мастер-план `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (следующий требует решения владельца/плана).
