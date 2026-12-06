# Статус разработки

| Спринт | Статус | Доказательства / остаток |
|---|---|---|
| S0 Technology Lab | IN_PROGRESS | CLI, Manticore HTTP-клиент, метрики, Zstd 1/3/6, smoke-фикстуры. Go 1.23.2: 7 unit/HTTP-contract tests, go vet, go test -race прошли. Сборка с zstdlab, дополнительный тест roundtrip, go vet и smoke-run libzstd 1.5.7 прошли. Реальный Manticore, корпус 10k+, RSS/SSD, PostgreSQL и конкурентная индексация пока не проверены. |
| S1 Installer & Security Foundation | IN_PROGRESS | Независимая подготовка: olyctl doctor и verify, тесты Ed25519/SHA-256/anti-downgrade и диагностики прошли. Развёртывание VPS не проверено. |
| S2 Data Foundation | IN_PROGRESS | Модель ролей, начальная SQL-миграция identity/workspace и RLS; PostgreSQL и авторизация ещё не проверены. |
| S3 Discovery | IN_PROGRESS | Нормализация URL, схема Frontier, SQL-контракты admission/lease/fencing/recovery; интеграция PostgreSQL не проверена. |
| S4 Adaptive Crawler | IN_PROGRESS | Проверка IP/DNS, HTTP transport с IP pinning и обязательным admission gate, приоритеты, интервалы актуализации, HTTP-состояния robots. Добавлены ограниченные парсеры robots и sitemap XML; Реализован цикл одного leased task: robots → gate → page → observation. Постоянный worker loop, authority service, sitemap traversal и кеш robots ещё не готовы. Добавлены MIME-фильтр, отдельные wire/decoded limits, gzip ratio и профили HTML/robots. Тест bounded body (7 сценариев), race/vet пройдены локально; интеграция транспорта не проверена. |
| S5 Document Intelligence | IN_PROGRESS | Ограниченная выборка sitemap, нормализация извлечённого текста, SHA-256, SimHash, защита SKU и сниппеты. Добавлены Zstandard codec и транзакционный приём одобренных документов. HTML tokenizer и живые SQL-тесты ещё не готовы. |
| S6 Index Lifecycle | IN_PROGRESS | Миграция документов и ревизий, SQL публикации/отзыва, реестр активных ревизий с fail-closed TTL; PostgreSQL read-source, синхронизация событий, барьер origin, 2 локальных теста race/vet; Транзакционное сохранение ревизий и index outbox; Добавлены схема Manticore, Index Writer, outbox lease/retry и fenced publication; HTTP/worker тесты по точным исходникам, race/vet пройдены; драйвер, reconciliation и живые SQL/HTTP-тесты ещё не готовы. Локально codec/validation race/vet пройдены. |
| S7 Search Language Core | IN_PROGRESS | QueryPlan, AND/OR, фразы, исключения, exact-host site:, read-only HTTP adapter; морфология на живом движке не проверена. |
| S8 Ranking & Quality | IN_PROGRESS | RRF, ограниченный title boost, разнообразие, двойная проверка ревизий и лимит параллелизма. 4 локальных теста, race и vet прошли на копии модулей с HTTP mock; калибровка и benchmark не проведены. |
| S9 Public Search Beta | IN_PROGRESS | SSR-обработчик формы и выдачи, CSP, no-store, адаптивный CSS и обработка ошибок; 2 локальных теста прошли. HTTP server, PostgreSQL event pump и запуск не готовы. |
| S10 SiteRank & Coverage | IN_PROGRESS | PageRank на ограниченном графе, дедупликация ссылок, Confidence и нейтральная оценка. 2 локальных теста race/vet пройдены; сбор графа, интеграция и Coverage не завершены. |
| S11 Webmaster | IN_PROGRESS | Модель property, DNS/file proof, криптографический challenge, точная область владения, начальная миграция и RLS; 2 локальных теста, race/vet пройдены по точным исходникам; сохранение подтверждения, модерация и UI ещё не готовы. |
| S12–S19 | NOT_STARTED | См. ROADMAP.md. |

Тесты Manticore используют локальный HTTP mock, а не работающий поисковый движок. Production gate: CLOSED. Go 1.23 — минимальная совместимость лаборатории; для production выбрать поддерживаемый исправляемый toolchain. Не публиковать лабораторный экземпляр Manticore.
