---
topics: [extensions, layout, manifest, revisions, keys, features, cli, run]
status: done
mode: default
started_at: 2026-12-29T19:45:00+03:00
deadline: 2026-12-30T03:45:00+03:00
finished_at: 2026-12-29T20:32:00+03:00
---
# 2026-12-29 — запуск пункта 13a: прелюд контрактного слоя расширений

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 13a)
Активный план: journal/plans/2026-12-29_extensions-prelude-contract-layer.md

## Полномочия и границы

- Согласовано владельцем 2026-12-29 (форма запуска, ~19:45 MSK): объём — весь пункт 13a, шаги 1–10 дочернего плана; следующие пункты мастера не начинать. Режим — обычный (не force). Оценка: оптимистично 4–5 ч, ожидаемо 6–7 ч; лимит 8 ч, абсолютный дедлайн `2026-12-30T03:45:00+03:00` (Europe/Moscow).
- Разрешено: изменение кода, конфигов, тестов и документации в рамках плана 13a; локальные тесты и проверки в изоляции (`go vet/build/test`, генерации, docs build); записи журнала (run, план, решения, дневник, backlog, мастер-план); локальные коммиты в ветке `feat/extensions-prelude`; merge 13a в `master` и push в `origin/master` после зелёного полного гейта и CI; создание трёх worktree после merge прелюда.
- Запрещено/исключено: подготовка Docker-стенда (сборка образа/smoke-container), нагрузочные замеры, создание вспомогательных инструментов исследования, правка `iwwwanow_infrastructure` и `iwwwanow_uiu`, force push, расширение объёма за пределы 13a, новые вопросы владельцу через блокирующее ожидание в цикле.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo.worktrees/feat/extensions-prelude`, ветка `feat/extensions-prelude` от `origin/master` `867f1521` (`docs(journal): finalize extensions prelude scope and session diary`).
- Исходное состояние: рабочее дерево чистое; `origin/master` совпадает с `master`; `origin` — `git@github.com:iwwwanow/owo.git`, SSH-агент содержит ключ.
- Связанные репозитории `iwwwanow_infrastructure`, `iwwwanow_uiu` не трогаются.

## Шаги плана

1. [ ] Зафиксировать контракт раскладки и резолвер путей
2. [ ] Реализовать строгий манифест, проверку маркера и слияние owner-конфига
3. [ ] Добавить активные и зарезервированные выключенные фичи расширений
4. [ ] Реализовать хранилище ревизий с пиннингом, хешированием, протоколом замены и логом
5. [ ] Реализовать минимальный интерфейс ключей с автогенерацией и безопасными правами
6. [ ] Перевести новые установки на flat-раскладку и подключить `OWO_ROOT`
7. [ ] Добавить gRPC-контракт управления расширениями и сгенерировать код
8. [ ] Добавить HTTP-фасад управления и перегенерировать OpenAPI
9. [ ] Добавить CLI-команды управления расширениями поверх gRPC
10. [ ] Обновить документацию и журнал, полный гейт и ревью, merge и три worktree

## Прогресс

- 2026-12-29T19:45+03:00 — запуск согласован; worktree `feat/extensions-prelude` создан от `origin/master` `867f1521`, запись запуска создана. Следующий шаг — шаг 1 (layout).
- 2026-12-29T20:15+03:00 — шаги 1–9 реализованы и закоммичены (`2865e256`, `63a346e6`): layout/manifest/marker/owner-config, reserved features, core manager с ревизиями/`.owo.tmp`/recovery, keystore, flat-пути в core/worker/скриптах/compose/Dockerfile, proto+`ExtensionManager` gRPC/serviceclient, gateway `/admin/extensions` + OpenAPI, CLI `owo extensions`, документация. Полный локальный гейт: `gofmt -l cmd internal` пусто, `git diff --check` чист, `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go test -race -coverprofile=coverage.out ./...` после фильтра `*.pb.go` — `total: (statements) 100.0%`; повторные `generate-proto.sh`/`generate-openapi.sh` без diff; `pnpm docs:build` зелёный; `bash -n`/`sh -n` скриптов зелёные. Запущен `code-reviewer` по diff ветки. Docker-стенд не запускался (запрещён владельцем). Следующий шаг — разобрать ревью, обновить план/журнал, merge/push и проверить CI.
- 2026-12-29T20:20+03:00 — `code-reviewer` завершён: 1 высокая (SFTP-видимость `.owo.tmp` — вынесена в backlog `journal/backlog/2026-12-29_service-tmp-sftp-exclusion.md`, recovery/skip hardening и удаление пустого `.owo.tmp`), 2 средние (required-валидация только на итоговом owner-конфиге; приоритет зарезервированного префикса по декодированному пути) и низкие (относительный `KEYS_DIR`, pin/location метаданных переиспользуемой ревизии, `--json` в CLI) исправлены; полный гейт и покрытие 100.0% перепроверены.
- 2026-12-29T20:24+03:00 — ревью-правки закоммичены (`7b1b92cf`), полный гейт повторно зелёный; ветка `feat/extensions-prelude` влита `--no-ff` в `master` (`55c5cf4a`) и запушена. CI на `55c5cf4a`: Release run `52573613932` (Test, Release, Build and Push Docker Image) — success, Docs run `52573613964` (Build docs, Deploy Pages) — success; semantic-release создал тег `v2.16.0`. Созданы worktree `~/Projects/iwwwanow_owo.worktrees/feat/server-modules`, `feat/script-library`, `feat/admin-panel` от `55c5cf4a`. Причина остановки: успех. Итог: `journal/backlog/2026-12-29_extensions-prelude-result.md`; дневник: `journal/diary/2026-12-29_extensions-prelude-contract-layer.md`; план: `journal/plans/2026-12-29_extensions-prelude-contract-layer.md` (status done, 11/11). Финализация записи — отдельный docs-коммит после merge.
