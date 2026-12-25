---
status: open
topics: [secrets, env, encryption, modules, worker]
---
# 2026-12-25 — зашифрованные секреты модулей (.env)

Тип: идея (владелец, 2026-12-25).

Владелец добавляет файл `.env` с нужными значениями; хранить значения в открытом виде на диске — перебор. Worker (будет реализован при работе над git-интеграцией/worker-сервисом) шифрует значения и кладёт рядом `.env.encrypted` (можно другой метод/имя), оригинальный `.env` удаляется; связанные серверные модули перезапускаются с нужными значениями. В рамках каждого инстанса — собственный ключ шифрования; ключи генерируются автоматически (см. журнальные заметки о безопасности и шифровании). Надо подумать над альтернативами — sops через CLI или что-то похожее; не согласовано.

Открытые вопросы: как добавлять новые значения после шифрования — владельцу пока не до конца понятно, обсудить позже. Где в целом хранить секреты серверных модулей; секреты вебхуков — кандидат на `.env.encrypted`. Ключи шифрования — в `owo.keys/` (`docs/architecture/extensions.md#instance-layout`); включение ключей в бэкап и состав бэкапа по группам открыты (`journal/backlog/2026-12-25_worker-service-boundaries.md`). Связано с `journal/backlog/2026-12-24_extension-security-and-limits.md`, `journal/backlog/2026-12-24_server-modules-runtime.md`, `journal/backlog/2026-12-24_events-webhooks-lifecycle.md`, `journal/backlog/2026-12-25_worker-service-boundaries.md`; документация — `docs/architecture/server-modules.md`, `docs/architecture/extensions.md`.
