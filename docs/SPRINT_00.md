# Sprint 0 — отчёт о промежуточной реализации

Дата: 2026-12-06. Реализована локальная лаборатория, а не production-поисковик.

Проверено: go test ./... (7 тестов), go vet ./..., go test -race ./...; go test -tags zstdlab ./..., go vet -tags zstdlab ./...; go run -tags zstdlab ./lab/storage. Среда: Linux amd64, Go 1.23.2, libzstd 1.5.7. Исходники лаборатории тестировались в локальной копии.

Smoke Zstd: четыре искусственных коротких текста, 348 исходных байт. Независимые кадры: уровень 1 — 328 байт; 3 — 333; 6 — 333. Декомпрессия побайтно совпала с оригиналом. Эти данные не являются основанием для выбора уровня сжатия реального корпуса.

Блокеры: Docker, Manticore и PostgreSQL отсутствуют в среде проверки; доступ к VPS не предоставлен. Нет разрешённого реального корпуса 10k+ и независимого набора разметки. S0 не VERIFIED; ни одна заявленная производственная метрика не подтверждена.

## S0 comparison runner
Run `python3 scripts/lab_compare.py --binary /private/build/oly-lab --corpus /private/lab/corpus.jsonl --queries /private/lab/queries.jsonl --repeat 3 --confirm-private-lab` on a dedicated loopback-only Manticore test host. Optional --port defaults to 9308. Review executable and use trusted immutable local files; credentials supplied through the existing lab environment, never in arguments or reports. Runs none, lemmatize_ru, lemmatize_ru_all sequentially on separate lab tables via the existing CLI. Each subprocess has a 2h deadline; after timeout inspect and clean any residual lab table manually on staging only. Preflight validates strict JSONL fields, IDs, bounded rows, judged IDs and grades; requires complete successful request counts and positive judgment coverage, checks SHA-256 after each run. Report flags 10k corpus and 1500 positive-judgment count targets separately; neither proves representativeness, independent judging or lawfulness. Record hardware, engine version and dataset provenance separately; keep immutable during run. No real comparison was run locally; no automatic production morphology selection. Python 3.13.5: 6 tests PASS and py_compile PASS on exact blobs listed in STATUS.md. Missing actual engine, lawful corpus, independent holdout, resource and concurrent load evidence remain acceptance blockers.
