---
status: done
topics: [services, docker, deploy, dev, smoke, diary]
---
# 2026-12-28 — переезд сервисов owo: фаза 9 (переходный деплой и dev)

## Что сделано

- Репо `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`. План: `journal/plans/2026-12-25_services-setup-migration.md` (фаза 9). Предыдущая фаза 8 — коммит `080d7167`, дневник `journal/diary/2026-12-28_services-setup-phase-8.md`.
- `Dockerfile`: собирает `/app/core`, `/app/gateway`, `/app/renderer`, `/app/worker`, `/app/owo` (CLI); добавлены дефолты loopback `CORE_LISTEN_ADDR=127.0.0.1:9001`, `RENDERER_LISTEN_ADDR=127.0.0.1:9002`, `CORE_ADDR=127.0.0.1:9001`, `RENDERER_ADDR=127.0.0.1:9002`.
- `scripts/docker-entrypoint.sh`: супервизор запускает и перезапускает `sshd`, `core`, `renderer`, `gateway`, `worker`; graceful stop шлёт `TERM` всем, ждёт до 9 с, затем `KILL`; sshd-контракт (runtime config, `SSH_PORT`, `PUBLIC_DIR`, host keys) сохранён.
- `scripts/smoke-container.sh`: проверка наличия всех пяти процессов, перезапуск `sshd` и каждого сервиса с восстановлением HTTP, отдельный контейнер fail-closed — `gateway` с недоступными core/renderer отдаёт `404` на `/`, `/assets/css/index.css` и `/backup`; остальные проверки (HTTP, SFTP, backup/cache, host keys, compose persistence, зомби) сохранены.
- Dev: `scripts/dev.sh` собирает сервисы в `tmp/bin/` и запускает локально с dev-дефолтами (`test/uploads`, `web/static`, `web/templates`, `tmp/cache`); `scripts/dev-run.sh` запускает `core`, `renderer`, `gateway`, `worker` и останавливает их по `TERM`/`INT`; `.air.toml` собирает все `cmd/*` и перезапускает `dev-run.sh`; `docker-compose.yml` (Air) дополнен loopback-адресами.
- Документация: обновлены `README.md`, `CLAUDE.md`, `docs/guide/{configuration,deployment,infrastructure,getting-started}.md` — сервисы, loopback-адреса, env по сервисам, worker-очистка кэша, супервизор entrypoint, dev-команды, smoke/fail-closed.

## Проверки

- `gofmt -l`, `git diff --check` — чисто; `go vet ./...`, `go build ./...` — зелёные.
- `go test -race -count=1 -coverprofile=... ./...` + фильтр `*.pb.go` — `total: (statements) 100.0%`; все рукописные пакеты 100.0%.
- `sh -n scripts/docker-entrypoint.sh scripts/dev.sh scripts/dev-run.sh`, `bash -n scripts/smoke-container.sh` — чисто.
- Владелец разрешил локальный Docker-стенд 2026-12-28: `docker build -t owo .` — образ собран; `./scripts/smoke-container.sh owo:latest` — `container smoke passed` (все процессы, перезапуски `sshd`/`gateway`/`renderer`/`core`/`worker`, HTTP-восстановление, fail-closed 404, SFTP, host keys, compose persistence).

## Остаток

- Не выполнено: фазы 10–11 плана (полный гейт и проверки границ; журнал/merge/push/CI). Merge/push не было; push требует отдельного согласования.
- Следующий шаг: фаза 10 — полный гейт, `generate-proto.sh`/`generate-openapi.sh` без diff, проверки границ импортов.
