---
status: open
topics: [extensions, versioning, install-dirs, timestamp, fs]
---
# 2026-12-25 — ревизии модулей в каталоге установки

Тип: идея; обсудить схему и имя каталога.

Идея владельца: хранить ревизии модулей в каталоге установки, например `.owo/extentions/<module-path-hash-with-last-date>/<module-url-hash-with-last-date>`; timestamp — время последнего изменения модуля из fs-метаданных; копия модуля приземляется в каталог extensions; каждая ревизия живёт независимо у потребителей.

## Обновление 2026-12-25

- Активная копия в каталоге модуля — копия, не симлинк — согласовано 2026-12-25 («копия сто процентов»).
- Идея хешировать каждую часть пути (`<source-key>/<module-path-key>/<revision>`) на случай сомнительных символов; вариант объединить `source-key` и `module-path-key` в один хеш (`/<source-key>/<module-path-key>`) — не согласовано.
- Хеш содержимого: владелец согласен, что хеш всего содержимого ревизии нужен; обсуждалось, что тогда timestamp может стать лишним и можно оставить только хеш содержимого; либо timestamp = время копирования (а не mtime модуля). Единое решение не принято.
- У локального модуля в любом случае есть URL: локальный `/some-url/module-dir/module-name.lua`, абсолютный `instance-name.owo.domain/module-dir/module-name.js`; отдельный `source-key` вроде `local` не нужен.
- Хранение: пока хранить все ревизии; политику чистки решить позже. Временное ограничение — 500 МБ на `owo.extensions/` (целевая раскладка `docs/architecture/extensions.md#instance-layout`; ранее `<install>/extensions`; писать ошибку/лог при заполнении), владелец решит позже.

## Открытые вопросы

- Имя/расположение каталога: целевая группа — `owo.extensions/` по раскладке `owo.<group>`/`<instance>.<group>`; написание `extensions` вместо `extentions` принято в раскладке; детальный sub-layout и миграция не согласованы.
- Схема хешей/вхождения timestamp/URL, как добавлять новые ревизии, где активная копия относительно uploads, механизм ограничения 500 МБ, формат лога.

Связано: `journal/backlog/2026-12-24_extension-versioning-and-timestamp.md`, `docs/architecture/extensions.md`, `journal/diary/2026-12-25_extension-architecture-contract.md`.
