---
status: done
topics: [extensions, scripts, community, native, decision]
---
# 2026-12-29 — решения владельца по библиотеке скриптов

Решения владельца 2026-12-29 по вопросам [Q1](2026-12-29_community-catalog-repo-open-question.md), [Q2](2026-12-29_community-client-sandbox-open-question.md), [Q3](2026-12-29_native-scripts-seeding-open-question.md) плана [2026-12-29_script-library-native-community](../plans/2026-12-29_script-library-native-community.md):

- Q1: community-каталог задаётся env `OWO_COMMUNITY_CATALOG_URL`, раскладка каталога `extensions/` как у native; без значения источник недоступен с понятной ошибкой; живой URL владелец задаст позже; тесты на локальных фикстурах.
- Q2: браузерная песочница community-клиентских скриптов в пункт 15 не входит — вынести в отдельную задачу/backlog; в пункте 15 реализуются trust-политика (native trusted по умолчанию, community/local untrusted, owner-флаг) и явное подключение через `.meta/index.js`; документация не должна утверждать, что песочница реализована.
- Q3: native-каталог наполнить, извлекая скрипты из всех страниц `https://iwwwanow.ru` рекурсивно; нейминг привести к чистому kebab-case и задедуплицировать; каждый скрипт оформить в `extensions/<name>/` как client-расширение (`config.yaml`, `index.js` с `// OWO`-маркером, нужные относительные модули); код не рефакторить — создать отдельную backlog-заметку на рефактор (не в этой итерации).

Также владелец согласовал запуск пункта 15: объём — шаги 1–11 плана, обычный режим, лимит 6 ч Europe/Moscow, разрешены журнал, локальные тесты/проверки, изменение кода/тестов/документации в рамках плана, локальные коммиты в `feat/script-library`, merge в `master` и push после зелёного гейта/CI и только после merge пункта 14; запрещены вспомогательные инструменты исследования, Docker-стенд/сборка образа/smoke-container и нагрузочные замеры. Запись запуска — `journal/runs/2026-12-29_script-library-native-community.md` (будет создана при старте).
