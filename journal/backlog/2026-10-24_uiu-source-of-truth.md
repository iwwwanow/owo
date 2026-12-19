# Источник правды стилей owo переносится в uiu

Решение: дизайн-систему ведёт uiu (`iwwwanow/uiu`), owo её только потребляет. Сейчас направление обратное: uiu копирует `web/static/css` скриптом `scripts/sync-owo.sh`, а свои отличия держит в `scripts/owo-deviations.css`. После переноса `owo.css` правится прямо в uiu, а `sync-owo.sh` и отдельный файл расхождений удаляются: расхождения становятся обычными правками в uiu. В owo `web/static/css` сводится к импорту стилей uiu. Заметки про найденные баги стилей (`code-font-size-compounds`, `roboto-mono-not-loaded`, `roboto-imported-unused`, `hr-standalone-component`) после переноса чинятся уже в uiu.

Как подключать — `2026-10-24_styles-from-uiu-submodule.md`, dev-режим — `2026-10-24_dev-override-mount-uiu.md`.

Обновление 2026-12-19: задача закрыта по плану `journal/plans/2026-12-19_styles-from-uiu.md` (дневник `journal/diary/2026-12-19_styles-from-uiu.md`). Источник правды стилей перенесён в uiu: `owo.css` правится прямо в uiu, `scripts/sync-owo.sh` и `scripts/owo-deviations.css` удалены, расхождения встроены в `owo.css`. В owo `web/static/css/index.css` сведён к `@import url("/static/uiu/owo.css");`, остальные css owo удалены. uiu опубликован в `origin/master` тегом `v0.11.1`, сабмодуль owo `web/static/uiu` закреплён на нём.
