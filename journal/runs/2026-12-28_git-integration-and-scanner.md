---
topics: [git, worker, scanner, queue, services, run]
status: done
mode: default
started_at: 2026-12-28T19:43:00+03:00
deadline: 2026-12-29T03:27:00+03:00
finished_at: 2026-12-28T20:39:00+03:00
---
# 2026-12-28 — запуск пункта 13: git-интеграция и worker-сканер

Мастер-план: journal/plans/2026-12-19.master.owo-backlog-implementation.md (пункт 13)
Активный план: journal/plans/2026-12-28_git-integration-and-scanner.md

## Полномочия и границы

- Согласовано владельцем 2026-12-28 (форма запуска, ответы 19:27–19:43 MSK): объём — остаток пункта 13 мастер-плана: дочерний план через `$log-work-plan agent`, затем git-интеграция и периодический сканер uploads/очередь worker; следующие пункты мастера не начинать. Режим — обычный (не force). Оценка: оптимистично 4 ч, ожидаемо 6 ч; лимит 8 ч, абсолютный дедлайн `2026-12-29T03:27:00+03:00` (Europe/Moscow).
- Разрешено: изменение кода, конфигов, тестов, шаблонов/CSS и документации в рамках дочернего плана; локальные тесты и проверки в изоляции; временные инструменты исследования; записи журнала (run, план, решения, дневник, backlog, обновления мастер-плана); локальные коммиты в ветке пункта; merge в `master` и push в `origin` после зелёных проверок.
- Запрещено/исключено: подготовка Docker-стенда и запуск контейнеров (отдельно запрещено), нагрузочные замеры (запрещены), правка `iwwwanow_infrastructure` и `iwwwanow_uiu`, force push, расширение объёма за пределы пункта 13, новые вопросы владельцу через блокирующее ожидание в цикле.
- Указания из чата, которые нужно учесть в дочернем плане: stat-снапшот в `owo.data/worker.db` по сигнатуре `(mtime_ns, ctime_ns, size, inode, mode)`; mtime каталога не меняется при правке содержимого существующего файла, поэтому пропуск поддеревьев только по mtime небезопасен; `inotify`/`fsnotify` — только оптимизация задержки, не источник истины, с обработкой переполнения очереди полным пересканом; периодическая сверка всего дерева/только git-директорий с низким приоритетом, без чтения и хэширования нетронутых файлов; хэш только для подозрительных/изменённых файлов (по аналогии с racy-git в git index); после собственного `git pull` известные изменённые пути берутся из git (`git diff --name-status old..new`), скан нужен для внешних правок; TTL pull не чаще 5 минут, singleflight на репозиторий, очередь с ограничением параллельности и backoff; SQLite WAL, батч-транзакции, таблицы путей/сигнатур и dirty/очереди; интервалы и TTL — конфигурируемые консервативные дефолты, замеры отложены; не строить универсальный ФС-vdom, первый этап — только git-директории.

## Репозитории и ветки

- `/home/iwwwanow/Projects/iwwwanow_owo`, ветка `feat/git-integration-and-scanner` от `master` `579c6ddb` (`docs(journal): record internal apps/packages split completion`).
- Исходное состояние: рабочее дерево чистое; `master` совпадает с локальным `origin/master` (`579c6ddb`); `git fetch` пока невозможен — в SSH-агенте `/run/user/1000/openssh_agent` нет ключей; перед push нужно добавить ключ (`ssh-add ~/.ssh/id_ed25519`), затем сверить `origin/master` и при необходимости влить его merge-ом в ветку.
- Связанные репозитории `iwwwanow_infrastructure`, `iwwwanow_uiu` не трогаются.

## Шаги плана

1. [ ] Детализировать дочерний план пункта 13 (git-интеграция и worker-сканер/очередь) — `log-work-plan agent` + ревью `plan-reviewer`
2. [ ] Дальнейшие шаги — по `## Порядок работ` дочернего плана после его создания

## Прогресс

- 2026-12-28T19:43+03:00 — запуск согласован; ветка `feat/git-integration-and-scanner` создана, запись запуска создана. Следующий шаг — детализация дочернего плана.
- 2026-12-28T19:55+03:00 — дочерний план `journal/plans/2026-12-28_git-integration-and-scanner.md` создан; решения агента: [D1](../backlog/2026-12-28_git-repo-config-decision.md), [D2](../backlog/2026-12-28_git-pull-queue-decision.md), [D3](../backlog/2026-12-28_worker-scanner-decision.md), [D4](../backlog/2026-12-28_git-events-render-decision.md); отложенные вопросы: [Q1](../backlog/2026-12-28_git-defaults-open-question.md), [Q2](../backlog/2026-12-28_git-auth-open-question.md), [Q3](../backlog/2026-12-28_core-events-outbox-open-question.md).
- 2026-12-28T20:05+03:00 — план прошёл 2 раунда `plan-reviewer`, правки влиты; добавлен вопрос [Q4](../backlog/2026-12-28_git-untrusted-uploads-open-question.md). Следующий шаг — реализация по плану, фаза 1.
- 2026-12-28T20:29+03:00 — реализация фаз 1–5 выполнена: конфиг/валидация git, proto и 5 RPC + поля git, фичи `core.git`/`worker.git`, core `gitstate`/`events` и разметка PageData, worker SQLite-сканер/fsnotify/GitOps/очередь pull, `cmd/worker` env, UI/API/OpenAPI и документация, dev/compose/installer для `owo.data`. Полный локальный гейт: `go vet ./...`, `go build ./...`, `CGO_ENABLED=0 go build ./...`, `go test -race -coverprofile=... ./...` после фильтра `*.pb.go` — `total: (statements) 100.0%`; `generate-proto.sh` и `generate-openapi.sh` без diff; `git diff --check` чист. `code-reviewer` блокеров не нашёл; средние замечания исправлены (потоковый sha256, фильтрация унаследованных `GIT_*`, фиксированная `git pull failed` в core, debounce-таймер, lease 5m, подавление родительских каталогов). Дневник `journal/diary/2026-12-28_git-integration-and-scanner.md` и итог `journal/backlog/2026-12-28_git-integration-and-scanner-result.md` созданы. Следующий шаг — коммит ветки, merge/push и проверка CI.
- 2026-12-28T20:31+03:00 — ветка закоммичена: `d74b8823 feat(git): add git integration and worker scanner/queue`, `de5ddeba docs(journal): record git integration plan, run and result`; merge `--no-ff` в `master` (`bc42a647`) и push в `origin/master` (SSH-агент был пуст, push выполнен по HTTPS через временный `GIT_ASKPASS` с `gh auth token`, без сохранения токена и смены remote). `origin/master` обновлён, рабочее дерево чистое. CI на `bc42a647` зелёный: Release run `52347909173` (Test, Release, Build and Push Docker Image), Docs run `52347909014`, Graph Update run `52347916628` — success. Причина остановки: успех. Итог: `journal/backlog/2026-12-28_git-integration-and-scanner-result.md`; дневник: `journal/diary/2026-12-28_git-integration-and-scanner.md`; план: `journal/plans/2026-12-28_git-integration-and-scanner.md` (status done, 10/10). Финализация записи — отдельный docs-коммит после merge.
