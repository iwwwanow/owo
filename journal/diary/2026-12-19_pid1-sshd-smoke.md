---
status: done
topics: [docker, sshd, sftp, smoke]
---
# 2026-12-19 — PID 1, sshd и smoke SSH/SFTP

## Что сделано

- Создана ветка `fix/pid1-sshd-smoke` от свежего `master` (`c1e22b29`), пункт 1 мастер-плана `journal/plans/2026-12-19.master.owo-backlog-implementation.md`.
- В `Dockerfile`: в `apk add --no-cache` добавлен `tini`, `ENTRYPOINT` заменён на `["/sbin/tini", "--", "/entrypoint.sh"]`; удалён неиспользуемый `echo "root:root" | chpasswd` (SSH только по ключу, `PasswordAuthentication no`).
- `scripts/docker-entrypoint.sh` переписан в супервизор: сохраняет подготовку `/root/.ssh`/`authorized_keys` и генерацию host keys `ssh-keygen -A` при отсутствии; запускает `/usr/sbin/sshd -D` и `/app/server` фоново; цикл `wait -n` + определение завершившегося процесса через `kill -0` (BusyBox ash `wait -n` не возвращает PID), перезапуск упавшего процесса с foreground-задержкой 1 с и логом в stderr; trap `TERM`/`INT` останавливает оба процесса (ожидание до ~9 с, затем `kill -9`) и сразу делает `exit 0`.
- Добавлен исполняемый `scripts/smoke-container.sh`: зависимости `docker`, `ssh`, `sftp`, `ssh-keygen`, `curl`; временные ключи/каталоги в `mktemp -d`, cleanup по `trap` (`EXIT`/`INT`/`TERM`), в том числе удаление root-owned файлов контейнером; контейнер A без смонтированных host keys (проверка PID 1 = `tini`, автогенерации RSA host key, HTTP `/`, `/static/css/index.css`, ресайз `?static&width=20&height=20`, `/backup`, SFTP `put`/`get` по ed25519-ключу, 10 SFTP-сессий и осиротевшего процесса без зомби, перезапуск sshd и сервера после `kill -TERM`, корректный `docker stop` с exit code 0); контейнер B с примонтированными `ssh_host_rsa_key`/`.pub` как в `docker-compose.image.yml` (совпадение host key с A, строгий `known_hosts` с динамическим портом, SFTP `get` ранее загруженного файла).
- Go-код не менялся; compose-файлы и CI workflow не менялись.

## Решения

- `tini` в образе как PID 1; `init: true` в `docker-compose.yml` и `docker-compose.image.yml` не добавлялся — двойной init не нужен. Репозиторий `iwwwanow_infrastructure` не трогали.
- Супервизор в entrypoint на shell, без supervisord/s6 и без отдельного Go-супервизора.
- Smoke-скрипт готовится как переиспользуемый задел для интеграционного smoke в CI/CD (пункт 12 мастер-плана, P4); в `.github/workflows/release.yml` сейчас не подключён.
- План `journal/plans/2026-12-19_pid1-sshd-smoke.md` прошёл 2 раунда ревью `plan-reviewer` (вердикт: готов); код прошёл ревью `code-reviewer`, замечания по smoke (неиспользуемый `nc`, trap на `INT`/`TERM`) исправлены.

## Проверки

- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`.
- `sh -n scripts/docker-entrypoint.sh`, `bash -n scripts/smoke-container.sh` — зелёные.
- `docker build -t owo .` — зелёный; `./scripts/smoke-container.sh owo:latest` — `container smoke passed`, все проверки ok; тестовые контейнеры и временный каталог удалены.
- Отдельно измерен `docker stop -t 10` на собранном образе: ~1.15 с, exit code 0 (без KILL).
- `coverage.out` после проверки удалён, рабочее дерево без лишних артефактов.

## Merge и CI

- Коммиты ветки: `8ee773fa` `docs(journal): add pid1 sshd smoke plan`, `e6923983` `fix(docker): supervise sshd and server with tini`; merge в `master` — `b2cd31cd` `Merge branch 'fix/pid1-sshd-smoke'`, запушено в `origin/master`.
- GitHub Actions run `50491457145` на `b2cd31cd`: `Test`, `Release`, `Build and Push Docker Image` — success; semantic-release выпустил `v2.0.1` (`2026-12-19T13:12:07Z`, https://github.com/iwwwanow/owo/releases/tag/v2.0.1).
- Открытых вопросов по пункту 1 нет; следующий пункт мастер-плана — 2 (hardening `/backup` и `/cache/clear`).
