# Статус разработки

| Спринт | Статус | Доказательства / остаток |
|---|---|---|
| S0 Technology Lab | IN_PROGRESS | CLI, Manticore HTTP-клиент, метрики, Zstd 1/3/6, smoke-фикстуры. Go 1.23.2: 7 unit/HTTP-contract tests, go vet, go test -race прошли. Сборка с zstdlab, дополнительный тест roundtrip, go vet и smoke-run libzstd 1.5.7 прошли. Реальный Manticore, корпус 10k+, RSS/SSD, PostgreSQL и конкурентная индексация пока не проверены. |
| S1–S19 | NOT_STARTED | См. ROADMAP.md. |

Тесты Manticore используют локальный HTTP mock, а не работающий поисковый движок. Production gate: CLOSED. Go 1.23 — минимальная совместимость лаборатории; для production выбрать поддерживаемый исправляемый toolchain. Не публиковать лабораторный экземпляр Manticore.
