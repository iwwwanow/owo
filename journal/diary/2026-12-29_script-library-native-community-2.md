---
status: done
topics: [extensions, scripts, native, community, cli]
---
# 2026-12-29 — пункт 15 после merge пункта 14: OpenAPI 3.1 и merge в master

- Продолжение запуска `journal/runs/2026-12-29_script-library-native-community.md` после merge пункта 14 (`48478d41`, тег `v2.17.0`): `origin/master` влит merge-ом, конфликты с `.meta`-раскладкой серверных модулей и OpenAPI 3.1 разрешены; gateway/OpenAPI переведены на декларативный 3.1, каталог `/admin/extensions/catalog` добавлен в `internal/packages/openapi31`.
- Ревью после merge нашло баг recovery при даунгрейде на переиспользованную committed-ревизию (backup терялся при отсутствии активной копии) и остаток пустого корня серверного модуля при неудачном Install — исправлено (`f720df02`), покрыто тестами.
- Финальный гейт: `go vet`/`go build`/`CGO_ENABLED=0 go build`, `go test -race` с фильтром `*.pb.go` — `total: 100.0%`, генерации proto/OpenAPI без diff, `pnpm docs:build`; ветка влита `--no-ff` в `master` (`c6ed38fb`) и запушена; Docs CI зелёный, Release CI `52597022497` — см. запись запуска.
- Подробности — `journal/runs/2026-12-29_script-library-native-community-2.md`, итог — `journal/backlog/2026-12-29_script-library-result.md`.
