---
status: done
topics: [cache, imagecache, config, lifecycle]
---
# 2026-12-20 — периодическая чистка кэша изображений

## Что сделано

- Ветка `feat/cache-cleanup` от свежего `origin/master` (`dffd7891`), влита `--no-ff` в `master`, запушена, удалена.
- `internal/config/config.go`: `DefaultCacheCleanupInterval = 120 * time.Hour` (5 дней), поле `Config.CacheCleanupInterval time.Duration`, env `CACHE_CLEANUP_INTERVAL` через `parsePositiveDuration`: пусто → default, иначе `time.ParseDuration`; ошибка парсинга или `<= 0` → ошибка старта с именем переменной. `Config` по-прежнему сравним через `==`.
- `internal/imagecache/cache.go`: метод `RunCleanup(ctx context.Context, interval time.Duration, logger *slog.Logger)`: при `logger == nil` берётся `slog.Default()`, `time.NewTicker(interval)` с `defer ticker.Stop()`, цикл `select` по `ctx.Done()` (возврат) и тику (вызов `Clear()`); ошибка `Clear` логируется через `logger.Warn("image cache cleanup failed", "error", err)`, цикл продолжается. `Clear()` и `POST /cache/clear` не менялись.
- `cmd/owo/main.go`: в `run()` после создания `httpServer` запускается горутина `imageCache.RunCleanup(cleanupCtx, cfg.CacheCleanupInterval, logger)`; по выходе из `run()` (штатный shutdown, ошибка listen/shutdown) `cancelCleanup()` отменяет context, `run()` дожидается закрытия `cleanupDone` — фоновая горутина не остаётся после возврата. `serve` и таймауты не менялись.
- Тесты: `internal/config/config_test.go` (дефолт `120h`, override `30m`/`48h`/`90s`, пусто, ошибки `abc`/`0s`/`-1h`/`5d`/`120`); `internal/imagecache/cache_test.go` (`RunCleanup` с интервалом `5ms`: очистка файла кэша, остановка по cancel, nil logger, повторяющиеся ошибки `Clear` логируются и цикл продолжается — с потокобезопасным буфером); `cmd/owo/main_test.go` (`TestMainCacheCleanup`: `CACHE_CLEANUP_INTERVAL=5ms`, периодическая очистка срабатывает до возврата `run()`, после выхода кэш пуст).
- `scripts/smoke-container.sh`: контейнер A запускается с `-e CACHE_CLEANUP_INTERVAL=1h` (проверка валидной env при старте; остальные проверки resize/`/cache/clear` без изменений).
- `README.md` (строка env-таблицы `CACHE_CLEANUP_INTERVAL` и абзац про фоновую полную очистку раз в интервал, ручной `POST /cache/clear` сохранён) и `CLAUDE.md` (пакет `imagecache`, env-таблица) обновлены.

## Решения и причины

- Решение владельца 2026-12-20: полная очистка существующим `Clear()` раз в `120h`, интервал через Go duration env, пусто = default, невалидно/неположительно = ошибка старта, без TTL и без отключения через `0`.
- `run()` не просто вызывает `defer cancelCleanup()`, а дожидается `cleanupDone` — так горутина гарантированно останавливается до выхода из `run()` (в тестах и при shutdown).

## Проверки

- `go test -race -coverprofile=coverage.out ./internal/config ./internal/imagecache ./cmd/owo` — 100% по пакетам, `total: (statements) 100.0%`; `coverage.out` удалён.
- `go vet ./...`, `go build ./...`, полный `go test -race -coverprofile=coverage.out ./...` — зелёные, `total: (statements) 100.0%`.
- `bash -n scripts/smoke-container.sh` — ок; `gofmt -l cmd internal` — пусто; `git diff --check` — чисто.

## Подводные камни

- `time.ParseDuration` не понимает `5d`/`120` без единиц — ошибка старта; в документации и примерах только `120h`/`48h`/`30m`.
- `Clear()` во время активного ресайза может удалить только что созданный файл/каталог (та же гонка, что у `/cache/clear`); следующий запрос пересоздаст кэш, ошибка ресайза откатывается на оригинал. Блокировок не добавляли.
- Тест ошибок `RunCleanup` использует защищённый мьютексом `slog`-буфер, иначе `go test -race` ловит гонку на `bytes.Buffer`.

## Остаток

- Финальная проверка и закрытие пункта 6 (шаг 10 плана): полный набор, `docker build`/smoke при необходимости, план `status: done`, все шаги `[x]`, итоговый дневник.
