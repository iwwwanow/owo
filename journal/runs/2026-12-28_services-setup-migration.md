---
topics: [services, grpc, gateway, worker, deploy, run]
status: done
mode: default
started_at: 2026-12-28T16:05:53+03:00
deadline: 2026-12-29T00:05:53+03:00
finished_at: 2026-12-28T16:34:00+03:00
---
# 2026-12-28 — запуск переезда на сетап сервисов (фазы 6–11)

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 13)
Активный план: journal/plans/2026-12-25_services-setup-migration.md

## Полномочия и границы

- Согласовано владельцем 2026-12-28: объём — фазы 6–11 плана, обычный режим (не force), лимит 8 ч (Europe/Moscow, дедлайн 2026-12-29T00:05:53+03:00). Оценка: оптимистично 4–5 ч, ожидаемо 6–7 ч.
- Разрешено: изменение кода, конфигов, тестов и документации в рамках плана; локальные тесты и проверки в изоляции; локальные коммиты в ветке `feat/services-setup`; записи журнала (run, план, дневник, backlog, мастер-план); создание временных исследовательских инструментов.
- Запрещено/исключено: git push и внешние публикации (отдельное согласование перед фазой 11), Docker-стенд и нагрузка без отдельного согласования (фаза 9), правка `iwwwanow_infrastructure`, расширение объёма, force push.
- Незакоммиченные пользовательские заметки `journal/backlog/2026-12-28_internal-app-pkg-structure.md`, `journal/backlog/2026-12-28_spec-first-http-go.md` и правка плана разделом «После переезда» не удаляются; правка плана сохраняется.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/services-setup`, HEAD `7d90b437`, base `master` `bbfdf711`.
- Исходное состояние: фазы 1–5 выполнены (коммиты `d8f0c977`, `c2d72ce0`, `348891b2`, `33a93dd9`), дневники `2026-12-26_services-setup-phase-{1-2,3,4}.md`, `2026-12-28_services-setup-phase-5.md`.
- `iwwwanow_infrastructure` не трогается.

## Шаги плана

1. [x] Ветка и план (выполнено ранее, до запуска)
2. [x] `internal/domain` и `internal/text` (выполнено ранее, `d8f0c977`)
3. [x] Protobuf/gRPC-контракты (выполнено ранее, `c2d72ce0`)
4. [x] Реестр фич в core (выполнено ранее, `348891b2`)
5. [x] Разделение core/renderer и serviceclient (выполнено ранее, `33a93dd9`)
6. [x] Gateway
7. [x] Worker и cmd
8. [x] Конфиг сервисов
9. [x] Переходный деплой и dev
10. [x] Полный гейт
11. [x] Журнал, merge, push, CI

## Прогресс

- 2026-12-28T16:05+03:00 — запуск согласован, запись создана; сверено состояние фаз 1–5.
- 2026-12-28T16:34+03:00 — завершение: все фазы 6–11 выполнены, `master` запушен (`ed1d523b`), CI (Docs и Release) зелёный; итог — `journal/backlog/2026-12-25_worker-service-boundaries.md`, дневник — `journal/diary/2026-12-28_services-setup-migration.md`. Причина остановки: успех. Блокирующих вопросов нет; следующий шаг — git-интеграция и worker-сканер (пункт 13 мастер-плана остаётся открытым).
- 2026-12-28T16:11+03:00 — фаза 6 (gateway) выполнена: `internal/gateway` (роутинг, гейтинг фич через core `ListFeatures` с fail-closed 404, auth, recovery, ресурсы/`?api`/`?static`/resize/`/assets`/backup/cache/SEO через gRPC core+renderer, `http.ServeContent`-адаптер uploads, маппинг gRPC-ошибок), `cmd/gateway`, `scripts/generate-openapi.sh` переведён на `./cmd/gateway,./internal/gateway`, `docs/public/openapi.json` обновлён (только `definitions` `server.*`→`gateway.*`). Проверки: gofmt, `go vet ./...`, `go build ./...`, `go test -race -coverprofile` по всем пакетам + фильтр `*.pb.go` → `total: (statements) 100.0%`; `internal/gateway` и `cmd/gateway` 100%.
- 2026-12-28T16:33+03:00 — фаза 11: журнал/дневник/backlog/мастер-план обновлены (коммит `a38906c3`), ветка `feat/services-setup` влита fast-forward в `master` и запушена в `origin/master` с согласия владельца. Release CI run 52304205738 — зелёный (Test/Release/Build and Push Docker Image), semantic-release создал тег `v2.14.0`; Docs run 52304205559 упал на coverage-гейте без фильтра `*.pb.go` (61.1%). Исправлено `.github/workflows/docs.yml` (тот же фильтр, что в `release.yml`, коммит `ed1d523b`), push; Docs run 52305442013 и Release run 52305442162 — зелёные (Build and Push Docker Image skipped, нового релиза нет).
- 2026-12-28T16:24+03:00 — фаза 10 (полный гейт) выполнена: `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile` + фильтр `*.pb.go` → `total: (statements) 100.0%`; `generate-proto.sh` и `generate-openapi.sh` без diff; границы импортов проверены (`domain` без I/O, `core` без renderer/gateway/worker, `renderer` и `gateway` без core-пакетов).
- 2026-12-28T16:21+03:00 — фаза 9 (переходный деплой и dev) выполнена: Dockerfile собирает core/gateway/renderer/worker/owo, entrypoint-супервизор управляет sshd и 4 сервисами, smoke проверяет процессы/перезапуски/восстановление HTTP и отдельный fail-closed gateway-контейнер (404 на `/`, `/assets`, `/backup`), добавлены `scripts/dev.sh`/`scripts/dev-run.sh`, обновлены `.air.toml`/`docker-compose.yml`/README/CLAUDE/docs guide. Проверки: `go vet/build/test` 100%, `sh -n`/`bash -n`, с согласия владельца `docker build -t owo .` и `./scripts/smoke-container.sh owo:latest` — `container smoke passed`.
- 2026-12-28T16:20+03:00 — фаза 8 (конфиги сервисов) выполнена: `internal/config` разведён на `LoadCore`/`LoadGateway`/`LoadRenderer`/`LoadWorker`, `cmd/*` переведены на них, `FEATURE_LEASE_TTL` читает только core, `OWO_DISABLED_FEATURES` валидируется по своим id. Проверки: `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile` + фильтр `*.pb.go` → `total: (statements) 100.0%`.
- 2026-12-28T16:15+03:00 — фаза 7 (worker и cmd) выполнена: `internal/worker`, `cmd/core|renderer|worker|cli`, удалены `cmd/owo`, `internal/server`, `internal/render`, `internal/content`, `internal/imagecache`, `internal/site`; контрактный тест OpenAPI перенесён в `internal/gateway`. Проверки: `go vet ./...`, `go build ./...`, `go test -race -count=1 -coverprofile` + фильтр `*.pb.go` → `total: (statements) 100.0%` (все пакеты, включая `cmd/*`, 100.0%).
