---
status: done
topics: [extensions, community, scripts, sandbox, security, open-question]
---
# 2026-12-29 — песочница community-клиентских скриптов открыта

ID: Q2. Источник: план [2026-12-29_script-library-native-community](../plans/2026-12-29_script-library-native-community.md) (шаги 4, 8), мастер-план [пункт 15](../plans/2026-12-19.master.owo-backlog-implementation.md). Community-клиентские скрипты — недоверенные; в плане реализуется trust-политика (community/local `trusted: false` по умолчанию, native trusted, owner-флаг через `set`/PATCH, owner-конфиг сохраняется), но фактическая песочница браузерного JS не реализуется без отдельного решения. `.meta/index.js` подключает модули как `<script type="module" src="/.../index.js?static">` того же origin; изоляция потребует архитектурного выбора (sandbox-iframe/worker с postMessage, отдельный origin/субдомен или иной контракт), что меняет поведение страниц и не согласовано в `2026-12-24_extension-security-and-limits.md`/`2026-12-24_raw-static-access-policy.md`. Это блокирует гарантию «untrusted community JS выполняется в песочнице»; рекомендация — вынести механизм песочницы в отдельную задачу/backlog и в пункте 15 ограничиться trust-политикой и явным подключением скриптов владельцем через `.meta/index.js`.

Решение владельца 2026-12-29: подробности — [2026-12-29_script-library-owner-resolutions](2026-12-29_script-library-owner-resolutions.md) (Q2).
