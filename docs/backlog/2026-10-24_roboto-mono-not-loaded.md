# Roboto Mono указан у code, но не загружается

В `web/static/css/font.css` у `code` стоит `font-family: "Roboto Mono", monospace`, но Roboto Mono нигде не подключается: в `@import` есть только Roboto Condensed и Roboto. Поэтому код рендерится системным monospace, а он на разных ОС разный. Только у тех, у кого Roboto Mono установлен локально, код выглядит так, как задумано. Нужно добавить Roboto Mono (400) в `@import` шрифтов, либо осознанно перейти на системный monospace и убрать имя шрифта из правила.

**Обновление 2026-11-17.** В uiu решено иначе: у `code` теперь шрифт `IosevkaTermSS14 Nerd Font` из `uiu/assets/fonts/` (воспроизводимая сборка `scripts/build-fonts.sh`). Это записано как расхождение с owo в `uiu/scripts/owo-deviations.css`. Когда owo начнёт брать стили из uiu сабмодулем, исправление придёт оттуда, и отдельно чинить здесь не нужно.
