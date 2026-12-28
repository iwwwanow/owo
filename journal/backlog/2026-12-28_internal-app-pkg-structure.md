---
status: done
topics: [architecture, go, internal]
---
# 2026-12-28 — деление internal на app и pkg

Тип: идея. Пакет `internal/` в проекте разрастается: в нём смешаны сервисы и просто доменные функции/классы, и внутренняя структура уже перегружена, хотя владелец хочет сохранить go-native подход. В официальной документации Go есть опциональный вариант разделения: `/internal/app/myapp` для кода приложения и `/internal/pkg/myprivlib` для общего внутреннего кода — владелец считает этот вариант неплохим для проекта, но названия `app` и `pkg` ему не нравятся — предпочтительнее `apps` и `packages` (`internal/apps/...` и `internal/packages/...`). Открытые вопросы требуют детального обсуждения: как именно разложить сервисы и domain по `internal/app` и `internal/pkg`; не должны ли пакеты сервисов (core, api, renderer и т.п.), из которых собираются образы, располагаться в `pkg` и что вообще значит «уходят в паблик» по стандартному подходу Go; связанный вопрос — spec-first как стандартный подход для HTTP-серверов в Go. Заниматься этим владелец планирует после текущей итерации архитектуры — не сейчас. Связано с `journal/backlog/2026-12-15_architecture-target-structure.md`.


Обновление 2026-12-28: выполнено по плану `journal/plans/2026-12-28_internal-apps-packages.md` (`status: done`). Пакеты сервисов перенесены в `internal/apps/...` (`core` с `content`/`site`/`imagecache`/`registry`, `gateway`, `renderer`, `worker`), общие пакеты — в `internal/packages/...` (`domain`, `text`, `contracts`, `serviceclient`, `config`). Per-service конфиги вынесены в `cmd/<service>/config.go`, общие примитивы парсинга и фич — в `internal/packages/config`. `option go_package` и скрипты генерации обновлены, `docs/public/openapi.json` не изменился; `internal/config` и `internal/contracts` удалены. Гейт `go vet`, `go build`, `go test -race` с фильтром `.pb.go:` — 100% statement; повторная генерация proto/OpenAPI без diff. Дневник сессии: `journal/diary/2026-12-28_internal-apps-packages.md`.
