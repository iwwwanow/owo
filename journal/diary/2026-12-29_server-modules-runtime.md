---
status: done
topics: [server, modules, lua, sqlite, events, openapi, backup, private]
---
# 2026-12-29 — реализация пункта 14: серверные модули и серверный рантайм

## Что сделано

- Ветка `feat/server-modules` от `master` `7c30808f` (worktree `~/Projects/iwwwanow_owo.worktrees/feat/server-modules`); запуск — `journal/runs/2026-12-29_server-modules-runtime.md`; итог — `journal/backlog/2026-12-29_server-modules-runtime-result.md`.
- Реализованы `.meta`-раскладка и адаптация ExtensionManager, Lua-рантайм и песочница с правами/лимитами/JSON Schema, SQLite-данные модулей, события v1 с durable outbox, `ServerModules` gRPC и gateway dispatch, генератор OpenAPI 3.1 и CLI `owo openapi`, группы бэкапов с SQLite-снимками, sensitive-политика `.env`, worker private-зеркало/шифрование, use-case модули `examples/server-modules/{graffiti-wall,flowers-comments}` и интеграционный тест без админки.
- Документация обновлена в `docs/architecture/{server-modules,extensions,services}.md`, `docs/guide/{configuration,deployment,content,infrastructure}.md`, `docs/api/index.md`, `CLAUDE.md`, `scripts/smoke-container.sh`; добавлены backlog-заметки по отложенному шифрованию данных модулей и retention/payload событий.
- Подробности состава, проверок и остатка — в итоговой заметке.

## Проверки

- `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go test -race -coverprofile=coverage.out ./...` с фильтром `*.pb.go` → 100.0%.
- `./scripts/generate-proto.sh` и `./scripts/generate-openapi.sh` повторно без diff; `pnpm docs:build` зелёный; `bash -n scripts/smoke-container.sh` зелёный.
- Два раунда `code-reviewer`; найденные проблемы исправлены (symlink на `.env` в бэкапе, ошибки zip-потока, reload/fingerprint и сохранение предыдущей версии, scope/children событий, gateway cap тела, стабильность `.env`, гонка mkdir ключей и др.). Docker-стенд не запускался по решению владельца.

## Интеграция

- Ветка влита `--no-ff` в `master` (`48478d41`), push выполнен; CI Release `52593244939` и Docs `52593244947` зелёные, тег `v2.17.0`. Открытые остатки: plaintext `module.db` (Q4), retention/payload событий, внешние вебхуки, passphrase-защита архивов.
