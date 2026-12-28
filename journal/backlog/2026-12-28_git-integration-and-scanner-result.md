---
status: done
topics: [git, worker, scanner, queue, result]
---
# 2026-12-28 — git-интеграция и scanner/worker: результат

Реализована git-интеграция (пункт 13 мастер-плана) по плану `journal/plans/2026-12-28_git-integration-and-scanner.md` в ветке `feat/git-integration-and-scanner` от `master` `579c6ddb`: конфиг `git` в uploads с валидацией путей и `originUrl`, фичи `core.git`/`worker.git`, core `gitstate` с очередью pull (TTL/backoff/singleflight/lease) и журналом `resource.changed`, worker со SQLite-снапшотом сканера, fsnotify-подсказками и GitOps (`git pull --ff-only`), UI с `card--git`/badge `git`/`git pull failed` и API-полями `isGit`/`gitFailed`. Подробности реализации — `journal/diary/2026-12-28_git-integration-and-scanner.md`, ход работ — `journal/runs/2026-12-28_git-integration-and-scanner.md`, решения D1–D4 — в `2026-12-28_*decision.md` рядом.

Проверки зелёные: `gofmt`, `go vet`, `go build` (в т.ч. `CGO_ENABLED=0`), `go test -race` с фильтром `*.pb.go` — 100.0% по рукописным пакетам, генерация proto (protoc 37.0) и OpenAPI воспроизводимы без diff, `git diff --check` чист; code review блокеров не нашёл, medium-замечания исправлены. Docker build/smoke и load benchmarks не запускались (явно запрещены в запуске).

Ограничения и открытые вопросы: Q1 — тюнинг дефолтов, Q2 — auth приватных репозиториев, Q3 — durable events/outbox, Q4 — граница доверия к ненадёжным uploads; `?static` по-прежнему отдаёт config/`.git`. Ветка закоммичена (`d74b8823`, `de5ddeba`), влита `--no-ff` в `master` (`bc42a647`) и запушена; CI на `bc42a647` зелёный (Release `52347909173`, Docs `52347909014`, Graph Update `52347916628`); финализация журнала — отдельный docs-коммит после merge. Следующий пункт мастер-плана — 14.
