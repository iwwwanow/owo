---
status: done
topics: [extensions, layout, manifest, revisions, keys, features, cli]
---
# 2026-12-29 — реализация пункта 13a: прелюд контрактного слоя расширений

## Что сделано

- Ветка `feat/extensions-prelude` от `master` `867f1521`; worktree `~/Projects/iwwwanow_owo.worktrees/feat/extensions-prelude`. Запуск — `journal/runs/2026-12-29_extensions-prelude-contract-layer.md`; итог — `journal/backlog/2026-12-29_extensions-prelude-result.md`.
- Реализованы `internal/packages/layout`, `internal/packages/extensions`, `internal/packages/keystore`, `internal/apps/core/extensions`, gRPC `ExtensionManager` + `serviceclient`, gateway `/admin/extensions` + OpenAPI, CLI `owo extensions ...`, резервные фичи и flat-раскладка в конфигах/скриптах/документации.
- Подробности состава, проверок и ограничений — в итоговой заметке `journal/backlog/2026-12-29_extensions-prelude-result.md`.

## Проверки

- `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go test -race -coverprofile=coverage.out ./...` с фильтром `*.pb.go` → 100.0%.
- `./scripts/generate-proto.sh` и `./scripts/generate-openapi.sh` повторно без diff; `pnpm docs:build` зелёный; `bash -n`/`sh -n` скриптов зелёные; Docker-стенд не запускался по решению владельца.

## Интеграция

- Ветка влита `--no-ff` в `master` (`55c5cf4a`), тег `v2.16.0`; CI Release `52573613932` и Docs `52573613964` зелёные; worktree `feat/server-modules`, `feat/script-library`, `feat/admin-panel` созданы от `55c5cf4a`. Открытые вопросы 13a: нет (внешние перенесены в пункты 14/23/25); SFTP-видимость `.owo.tmp` — `journal/backlog/2026-12-29_service-tmp-sftp-exclusion.md`.
