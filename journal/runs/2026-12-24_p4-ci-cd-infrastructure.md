---
topics: [p4, ci-cd, infrastructure, installer, ssh, run]
status: done
mode: force
started_at: 2026-12-24T19:53:36+03:00
deadline: 2026-12-25T01:53:36+03:00
finished_at: 2026-12-24T20:15:09+03:00
---
# 2026-12-24 — запуск P4: CI/CD и инфраструктура

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 12)
Активный план: journal/plans/2026-12-22_p4-ci-cd-infrastructure.md

## Полномочия и границы

- Согласовано владельцем 2026-12-24: все 4 задачи P4 (фазы 2–6 плана), режим force, ожидаемо 4 ч, лимит 6 ч (Europe/Moscow, дедлайн 2026-12-25T01:53:36+03:00).
- Разрешено: записи в журнал (runs, планы, дневник, итоги), локальные тесты и проверки, изменение кода и конфигов owo, локальный Docker-стенд для smoke и проверки установщика, локальные коммиты, push в origin/master по плану (включая локальный docs-коммит 7a2e2664).
- Запрещено/исключено: изменения в `iwwwanow_infrastructure` (решение владельца 2026-12-23), правки прода, force push, расширение объёма без отдельного согласования.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo`, исходная ветка `master` на `7a2e2664` (ahead origin/master на 1 docs-коммит), далее ветки задач от свежего `master`: `feat/p4-ssh-config`, `feat/p4-host-keys`, `feat/p4-named-volumes`, `feat/p4-installer`.
- `iwwwanow_infrastructure` не трогается.

## Шаги плана

1. [x] Открытые решения зафиксированы, план/ссылка в мастер-плане закоммичены
2. [x] Задача 1: доработка SSH в образе (`feat/p4-ssh-config`)
3. [x] Задача 2: сохранение host keys (`feat/p4-host-keys`)
4. [x] Задача 3: uploads backup / bind-mounts (`feat/p4-named-volumes`)
5. [x] Задача 4: CLI-установщик `curl | sh` (`feat/p4-installer`)
6. [x] Проверки: gofmt, vet, build, тесты 100%, образ, smoke
7. [x] Документация
8. [x] Ревью, merge и push каждой задачи; журнал/backlog/мастер-план

## Прогресс

- 2026-12-24T19:57+03:00 — шаг 1 плана подтверждён (решения и план уже закоммичены ранее, шаг отмечен `[x]`); запуск и границы согласованы владельцем.
- 2026-12-24T20:00+03:00 — задача 1 (SSH): entrypoint рендерит `/tmp/owo_sshd_config` из `/etc/ssh/sshd_config` с `ForceCommand internal-sftp -d "$PUBLIC_DIR"` и заменой `Port` при заданном `SSH_PORT`; compose использует `${SSH_HOST_PORT:-2222}:${SSH_PORT:-22}`; smoke проверяет дефолт, `SSH_PORT=2222` и read-only `sshd_config` с Port 2222 + кастомным `PUBLIC_DIR`. Проверки зелёные: gofmt/vet/build, тесты 100.0%, `docker build`, `scripts/smoke-container.sh owo`, `docker compose config`.
- 2026-12-24T20:02+03:00 — задача 2 (host keys): smoke проверяет совместимость с существующей установкой `./owo/ssh_keys` (RSA 4096, монтирование отдельных файлов) вместе с read-only `sshd_config` и кастомным `PUBLIC_DIR`; генерация при отсутствии ключей и сохранение fingerprint при пересоздании уже покрыты контейнерами A/B. `scripts/smoke-container.sh owo` зелёный.
- 2026-12-24T20:03+03:00 — задача 3 (bind-mounts): smoke поднимает временный compose-проект с bind-mounts `./owo/uploads`, `./owo/cache`, `./owo/authorized_keys`, `./owo/ssh_keys/...`, загружает файл по SFTP, делает `docker compose down` без `-v` и `up -d`, проверяет файл по HTTP и SFTP; данные и host key сохраняются. `scripts/smoke-container.sh owo` зелёный; `docker-compose.image.yml` уже использует bind-mounts, инфраструктура не менялась.
- 2026-12-24T20:05+03:00 — задача 4 (установщик): добавлен `scripts/install.sh` (POSIX `sh`, `docker-compose.yml` с маркером, `./owo/{uploads,cache,authorized_keys,ssh_keys}`, ключи из аргументов/env/файла/существующего `authorized_keys`/хоста/`~/.ssh/*.pub`/`/dev/tty`, дописывание без дублей, генерация RSA 4096 только при отсутствии, `:latest`/`OWO_VERSION`/`--version`, `update`, `OWO_SKIP_PULL`, `OWO_IMAGE`, идемпотентное обновление); `scripts/owo-init.sh` удалён. Стенд: чистая установка с pull `ghcr.io/iwwwanow/owo:latest` по `curl | sh` (stdin занят) — HTTP 200, SFTP/SSH по ключу; повторный запуск/`update --version pinned` — данные и fingerprint сохранены, ключи дедуплицированы; миграция существующей `./owo` — fingerprint/uploads/authorized_keys сохранены; ошибки (чужой `docker-compose.yml`, невалидный ключ, невалидная версия, нет ключа без tty) отклоняются до запуска. Замечание: entrypoint `chown root:root` на `/root/.ssh/authorized_keys` меняет владельца bind-mount файла; повторный запуск установщика на сервере предполагает root/sudo, для не-root добавлена явная ошибка прав.
- 2026-12-24T20:08+03:00 — код-ревью `feat/p4-installer` (code-reviewer): исправлены замечания — комментарии в `authorized_keys` больше не считаются активными ключами (`key_exists`/`valid_key_count`), `add_file_lenient` пропускает нечитаемые файлы, `OWO_IMAGE` не принимает `@` (digest), публичный ключ пишется через временный файл; `docker-compose.image.yml` передаёт `SSH_PORT` в контейнер. Проверки после merge `origin/master` (`static-to-assets`): `sh -n`/busybox `sh -n`, `gofmt -l cmd internal` пусто, `go vet ./...`, `go build ./...`, `go test -race` — `total: (statements) 100.0%`, `docker compose config` с `SSH_PORT=2222`, `docker build -t owo .`, `scripts/smoke-container.sh owo` зелёный. Документация обновлена (`getting-started.md`, `configuration.md`, `deployment.md`, `infrastructure.md`, `CLAUDE.md`), замечание про `chown root:root` в entrypoint задокументировано.
- 2026-12-24T20:15+03:00 — завершение: ветка `feat/p4-installer` влита в `master` (`f963d82a`), push в `origin/master`; CI на `f963d82a` зелёный (Docs, Release — Test/Release/Build and Push Docker Image), semantic-release создал тег `v2.13.0`. План `status: done`, пункт 12 мастер-плана закрыт; итог — `journal/backlog/2026-12-24_p4-ci-cd-infrastructure.md`, дневник — `journal/diary/2026-12-24_p4-ci-cd-infrastructure.md`. Причина остановки: успех; блокирующих вопросов нет; далее нужны решения владельца по пунктам 13–24 мастер-плана.
