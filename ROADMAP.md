# AIONET — инженерные спринты

| Sprint | Результат и условие перехода |
|---|---|
| S0 | Прототип Manticore, морфология, хранилище, эталонная разметка, воспроизводимые измерения; выбрать стек по результатам. |
| S1 | Подписанный автоустановщик, TLS, WireGuard, WebAuthn, секреты, изоляция; установить и восстановить на чистом VPS. |
| S2 | PostgreSQL, OLY ID, проекты, роли, RLS, аудит; проверить tenant isolation. |
| S3 | Discovery, реестр, нормализация, Frontier, lease/fencing, import; проверить ограничения очередей. |
| S4 | Safe Fetch, robots, sitemap, адаптивный обход; пройти SSRF, crawl traps и ресурсные тесты. |
| S5 | Извлечение, классификация, дедупликация, Zstd, ограниченный граф; измерить качество и байты/документ. |
| S6 | Ревизии, outbox, writer, исключения, сверка; проверить гонки и восстановление. |
| S7 | QueryPlan, морфология, операторы, сущности, исправления; языковые тесты. |
| S8 | Retrieval, RRF, калибровка и Search Laboratory; 1500 размеченных запросов, holdout. |
| S9 | Публичный поиск, сниппеты, кеш, admission, launch mode; ограниченная бета после gate. |
| S10 | SiteRank, PageRank, Coverage Intelligence; нейтральность неизвестных сайтов. |
| S11 | Webmaster, ownership, модерация, индексация; проверка областей владения. |
| S12 | Метрика, счётчик, отчёты, квоты; изоляция Collector. |
| S13 | Business Search, Growth Engine; проверяемые данные и полезные страницы. |
| S14 | Site Search, API, тарифы, биллинг; реальные платежи и сверка. |
| S15 | Polza AI, RAG, Budget Guard, Wordstat; проверка источников и расходов. |
| S16 | Maps, PostGIS, импорт разрешённых организаций. |
| S17 | Capacity: 500k документов, 20 QPS, P95 ≤300 мс API, 2h load, 24h soak. |
| S18 | ASVS, security/fault injection, восстановление на чистой системе. |
| S19 | Production release, Launch Gate, симуляция первого месяца. |

В каждом спринте: интеграционные и security-тесты, отсутствие P0/P1 для затронутого релиза, отчёт с фактическими доказательствами. Сроки и цели не являются измеренными результатами.

## Обязательная архитектурная программа A1–A13

Полное дополнение к ТЗ, задачи, зависимости, критерии и ограничения: [docs/RESOURCE_EFFICIENT_SEARCH.md](docs/RESOURCE_EFFICIENT_SEARCH.md). Исходные спринты S0–S19 сохраняются. Следующий A-спринт — A1; совместимые задачи продукта продолжаются без отмены обязательных проверок.

| Спринт | Направление |
|---|---|
| A1 | Baseline & audit, полный staging gate |
| A2 | SmartCrawler: transport, conditional HTTP, RSS/Sitemap |
| A3 | Predictive scheduler, профили и шаблоны |
| A4 | Sync API и IndexNow |
| A5 | CMS connectors и Common Crawl |
| A6 | Compact storage, CAS/GC, дедупликация |
| A7 | Engine abstraction, Manticore/Tantivy/PISA benchmarks |
| A8 | Ranking, selective rerank, sharding |
| A9 | Компактный frontier и очереди |
| A10 | Инкрементальный SiteRank |
| A11 | Governor и распределённые воркеры |
| A12 | Ops UI, installer, migration/restore |
| A13 | Ступенчатые capacity/quality/security испытания |

Порядок перехода определяется зависимостями полного ТЗ; не внедрять непроверенные эксперименты в рабочий профиль. Бюджет 3–5 тыс. ₽/мес. 10–20 млн страниц — экспериментальная цель, не обещанный объём.

Implementation status is distinct from server acceptance. `IMPLEMENTED_PENDING_ACCEPTANCE` means initial defined functionality is present in source; `VERIFIED` still requires all original gates. See STATUS.md.
