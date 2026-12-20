---
status: open
topics: [git, directories, templates, errors]
---
# 2026-12-20 — git-интеграция одним подробным проходом

Git-интеграцию нужно делать одним прогоном и довольно детально, а не дробить на мелкие отдельные ветки: `originUrl` в конфиге директории, кешируемый `git pull` не чаще раза в 5 минут, стилевое выделение git-репозитория (на карточке и на странице), сообщение об ошибке `git pull failed`. Решение владельца 2026-12-20.

Сюда же перенесена из пункта 7 мастер-плана фича расширяемых header/footer через `.meta` (логика `index` md/html/css/js для `footer.*` и `header.*`, вопрос наследования и исследования подходов — см. `journal/backlog/2026-12-20_extensible-header-footer.md`), чтобы обсудить и сделать её вместе с git-интеграцией.

Источники: удалённый `journal/planning.md` (коммит `c1e22b29^`: git pull с кешем не чаще раза в 5 минут, стилевое выделение git-директорий, `render error message; on git failed, например`), `journal/plans/2026-04-01_roadmap-v2.md` (v1.11), `journal/backlog/2026-03-16_legacy-backlog.md`. Связано: `journal/plans/2026-12-19.master.owo-backlog-implementation.md` (пункт 8), `journal/backlog/2026-12-20_extensible-header-footer.md`. Детали и открытые вопросы — в дочернем плане пункта 8.
