# Статус разработки

| Спринт | Статус | Доказательства / остаток |
|---|---|---|
| S0 Technology Lab | IN_PROGRESS | CLI, Manticore HTTP-клиент, метрики, Zstd 1/3/6, smoke-фикстуры. Go 1.23.2: 7 unit/HTTP-contract tests, go vet, go test -race прошли. Сборка с zstdlab, дополнительный тест roundtrip, go vet и smoke-run libzstd 1.5.7 прошли. Реальный Manticore, корпус 10k+, RSS/SSD, PostgreSQL и конкурентная индексация пока не проверены. |
| S1 Installer & Security Foundation | IN_PROGRESS | Независимая подготовка: olyctl doctor и verify, тесты Ed25519/SHA-256/anti-downgrade и диагностики прошли. Развёртывание VPS не проверено. |
| S2 Data Foundation | IN_PROGRESS | Модель ролей, начальная SQL-миграция identity/workspace и RLS; PostgreSQL и авторизация ещё не проверены. |
| S3 Discovery | IN_PROGRESS | Консервативная нормализация URL и тесты; Frontier и Scheduler ещё не реализованы. |
| S4–S19 | NOT_STARTED | См. ROADMAP.md. |

Тесты Manticore используют локальный HTTP mock, а не работающий поисковый движок. Production gate: CLOSED. Go 1.23 — минимальная совместимость лаборатории; для production выбрать поддерживаемый исправляемый toolchain. Не публиковать лабораторный экземпляр Manticore.
