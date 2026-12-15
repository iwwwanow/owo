# Roboto Mono указан у code, но не загружается

В `web/static/css/font.css` у `code` стоит `font-family: "Roboto Mono", monospace`, но Roboto Mono нигде не подключается: в `@import` есть только Roboto Condensed и Roboto. Поэтому код рендерится системным monospace, а он на разных ОС разный. Только у тех, у кого Roboto Mono установлен локально, код выглядит так, как задумано. Нужно добавить Roboto Mono (400) в `@import` шрифтов, либо осознанно перейти на системный monospace и убрать имя шрифта из правила.

**Обновление 2026-12-15.** Отказались от Iosevka в веб-стилях: это системный шрифт терминала, а в дизайн-системе ему не место, тем более в Nerd Font-сборке. У `code` теперь `Roboto Condensed` — он уже подключён в `font.css` через Google Fonts (тот же `@import` с 400/700 и italic 300/700). Правило в owo исправлено, в uiu расхождение по шрифту `code` убрано.
