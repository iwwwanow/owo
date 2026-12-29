---
status: done
topics: [extensions, scripts, native, community, cli]
---
# 2026-12-29 — библиотека скриптов native и community

- Пункт 15 реализован в ветке `feat/script-library` по плану `journal/plans/2026-12-29_script-library-native-community.md`: источники native/community с пиннингом и безопасной загрузкой архивов, trust-дефолты, активная ревизия, RPC/HTTP/CLI каталога, фичи `core.script-library`/`gateway.script-library`.
- Из публичных страниц `https://iwwwanow.ru` рекурсивно извлечены 7 page-скриптов; три идентичных year-sort объединены; в `extensions/` оформлены 5 client-расширений (`home-layout`, `code-cards`, `collection-year-sort`, `square-covers`, `project-carousel`) с чистыми именами без рефакторинга кода; рефактор вынесен в `journal/backlog/2026-12-29_native-page-scripts-refactor.md`.
- Полный гейт и `pnpm docs:build` зелёные (`total: (statements) 100.0%` после фильтра `*.pb.go`, генерации proto/OpenAPI без diff); `code-reviewer` пройден, фикс redirect-порта внесён.
- Итог и ограничения — `journal/backlog/2026-12-29_script-library-result.md`, запуск — `journal/runs/2026-12-29_script-library-native-community.md`. Merge/push не выполнены: ждут merge пункта 14 и перевода gateway/OpenAPI на 3.1.
