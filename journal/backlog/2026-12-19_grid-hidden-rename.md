---
status: open
topics: [styles, uiu, naming, templates]
---
# 2026-12-19 — переименование grid--hidden в абстрактный модификатор

Модификатор `grid--hidden` (высота карточек 80px) теперь используется не только для скрытых `.`-ресурсов, но и для `#`-карточек в сетках `grid-demoted` и `grid-{slug}-demoted`, поэтому название вводит в заблуждение. Нужно дать более абстрактное имя (например, `grid--compact` или `grid--short`) и переименовать его в `iwwwanow/uiu` (`owo.css`, витрина `index.html`, README) с обновлением классов в шаблонах owo (`content.fragment.html.tmpl`). Стили ведутся в `uiu`, поэтому изменение потребует отдельного релиза и обновления сабмодуля `web/static/uiu`. Контекст появления — пункт 5 мастер-плана (`journal/plans/2026-12-19_naming-and-order.md`).
