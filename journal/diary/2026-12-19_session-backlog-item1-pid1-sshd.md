---
status: done
topics: [session, backlog, docker, sshd, sftp, ci, release]
---
# 2026-12-19 — сессия: пункт 1 backlog (PID 1, sshd, smoke SSH/SFTP)

## Что сделано

- В начале сессии: репозиторий `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `master` на `c1e22b29` (`docs(journal): add backlog master plan and retire planning checklist`), мастер-план уже записан, шаг 0 выполнен; пункт 1 не начат. В конце основной работы (до коммита этого дневника): `master` и `origin/master` на `2194692e`, рабочее дерево чистое.
- Создан дочерний план `journal/plans/2026-12-19_pid1-sshd-smoke.md` через `log-work-plan` без `master`; в нём строка `Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 1)`, в пункт 1 мастер-плана добавлена ссылка `План: journal/plans/2026-12-19_pid1-sshd-smoke.md`. План прошёл 2 раунда ревью `plan-reviewer` (раунд 1 — блокер по супервизору закрыт, раунд 2 — вердикт «готов»); финальный `status: done`, все 8 шагов `[x]`.
- Ветка `fix/pid1-sshd-smoke` от свежего `master` (`c1e22b29`), коммиты: `8ee773fa docs(journal): add pid1 sshd smoke plan`, `e6923983 fix(docker): supervise sshd and server with tini`; merge в `master` — `b2cd31cd Merge branch 'fix/pid1-sshd-smoke'`; затем docs-коммиты `be18ccf4 docs(journal): record pid1 sshd smoke merge and CI` и `2194692e docs(journal): mark pid1 sshd smoke plan complete`. Локальная ветка `fix/pid1-sshd-smoke` удалена.
- Изменения: в `Dockerfile` добавлен `tini` в `apk add --no-cache`, убран `echo "root:root" | chpasswd`, `ENTRYPOINT ["/sbin/tini", "--", "/entrypoint.sh"]`; `scripts/docker-entrypoint.sh` переписан в супервизор sshd и `/app/server` (`wait -n` + `kill -0`, перезапуск упавшего с foreground `sleep 1`, trap `TERM`/`INT` с ожиданием до ~9 с и `exit 0`); добавлен исполняемый `scripts/smoke-container.sh`; `docker-compose.yml` и `docker-compose.image.yml` не менялись (`init: true` не добавлялся); `iwwwanow_infrastructure` не трогали; Go-код и `.github/workflows/release.yml` не менялись.
- Обновлены журнал и backlog: `journal/backlog/2026-10-14_zombie-sshd-pid-limit.md` (добавлено «Обновление 2026-12-19»), создан `journal/diary/2026-12-19_pid1-sshd-smoke.md` (подробности реализации, решений и проверок — в нём), план `2026-12-19_pid1-sshd-smoke.md` — `status: done`. Чекбокс пункта 1 в `## Порядок работ` мастер-плана оставлен `[ ]` (блок правит человек); ссылка на план в пункте есть.
- Ревью кода `code-reviewer` проведено; замечания по smoke (неиспользуемый `nc`, trap на `INT`/`TERM`) исправлены; длительность `docker stop` проверена.

## Решения и причины

- `tini` в образе как PID 1, в compose `init: true` не добавлять (образ самодостаточен, двойной init не нужен), инфраструктуру не трогать.
- Супервизор на shell без supervisord/s6/отдельного Go-супервизора.
- Удалить неиспользуемый `root:root` (SSH только по ключу, `PasswordAuthentication no`).
- `scripts/smoke-container.sh` — переиспользуемый локальный задел для P4 CI, в `release.yml` пока не подключён.
- Коммит `fix(docker)` закономерно выпустил патч-релиз `v2.0.1` и образ.
- Журнал обновлён в ветке до merge; старые датированные планы не правились.

## Проверки

- `go vet ./...`, `go build ./...`, `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`; `sh -n scripts/docker-entrypoint.sh`, `bash -n scripts/smoke-container.sh` — зелёные; `docker build -t owo .` — зелёный.
- `./scripts/smoke-container.sh owo:latest` — `container smoke passed`: PID 1 = `tini`, RSA host key генерируется и совпадает с отдаваемым, HTTP `/`, `/static/css/index.css`, ресайз `?static&width=20&height=20`, `/backup`, SFTP `put`/`get` по ed25519-ключу и сверка содержимого, 10 SFTP-сессий + осиротевший процесс без зомби, перезапуск sshd и сервера после `kill -TERM`, `docker stop` с exit code 0, host key сохраняется при пересоздании контейнера с примонтированными ключами, строгий `known_hosts` с динамическим портом, SFTP `get` в контейнере B; контейнеры и временные файлы удалены.
- Отдельно измерен `docker stop -t 10` на собранном образе: ~1.15 с, exit code 0. `coverage.out` удалён.
- CI: GitHub Actions run `50491457145` на `b2cd31cd` — `Test`, `Release`, `Build and Push Docker Image` success; semantic-release выпустил `v2.0.1` (`2026-12-19T13:12:07Z`, https://github.com/iwwwanow/owo/releases/tag/v2.0.1). Docs-only runs `50491985321` (`be18ccf4`) и `50492001964` (`2194692e`) — success, Docker skipped (новой версии нет).

## Подводные камни

- BusyBox ash `wait -n` в Alpine 3.22.1 не возвращает PID завершившегося процесса — определять через `kill -0`.
- Trap `TERM`/`INT` прерывает `wait -n`, поэтому trap обязан сразу делать `exit 0`, иначе цикл перезапустит остановленные процессы.
- `kill -0` в условном контексте из-за `set -eu`; задержка перезапуска — foreground `sleep 1`.
- Smoke должен чистить root-owned файлы `uploads`/`cache`, созданные контейнером (через `docker run --rm --entrypoint sh -v "$WORK:/work" ... rm -rf /work/*`), иначе `rm -rf "$WORK"` падает; `trap cleanup EXIT` + `INT`/`TERM`.
- `ForceCommand internal-sftp -d /var/www/owo/uploads` — проверять файлы через `sftp`, а не интерактивный ssh.
- Для динамического порта запись `known_hosts` формата `[127.0.0.1]:<port> <keytype> <base64>`.
- `tini` + `docker stop` без KILL проверены; docs-only push запускает CI без нового релиза и без docker-сборки.

## Остаток

- Пункты 2–12 мастер-плана не начаты; следующий — пункт 2 (hardening `/backup` и `/cache/clear`), по нему открыт вопрос владельца о способе защиты и лимитах (решение до кода).
- Существующий `init: true` в `iwwwanow_infrastructure/stacks/ru-timeweb/owo/compose.yml` после выката образа с `tini` избыточен — убирать отдельной согласованной инфраструктурной задачей, не в этой сессии.
- Контейнерный smoke пока не подключён к CI (относится к пункту 12, P4); удалённый прод-деплой/прод-проверка после `v2.0.1` не выполнялись.
