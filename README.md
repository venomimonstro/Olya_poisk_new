# OLY Search 12.0

Независимая поисковая экосистема. Разработка S0–S19 напрямую в main, без CI/Actions. VPS до 5000 ₽/мес.

## Sprint 0 — Technology Lab

Лаборатория работает с отдельным локальным экземпляром Manticore через HTTP. Не предназначена для публичного доступа или production.

```sh
go test ./...
go vet ./...
go run ./cmd/oly-lab -corpus lab/fixtures/corpus.jsonl -queries lab/fixtures/queries.jsonl
```

По умолчанию Manticore ожидается на 127.0.0.1:9308; при включенной аутентификации задайте OLY_LAB_USER и OLY_LAB_PASSWORD локально. Для сравнения повторите с -morphology lemmatize_ru_all. Лаборатория создаёт отдельную случайно именованную таблицу и удаляет её после эксперимента. Не подключать к production.

Корпус JSONL: id (положительное целое), title, body. Запросы JSONL: query, grades (объект ID → релевантность 0–3). Для полноценного исследования нужны разрешённые документы и независимая разметка; приложенные примеры проверяют контракт, а не качество на реальном интернете.

См. STATUS.md, ROADMAP.md, docs/ARCHITECTURE.md и docs/BENCHMARKS.md. Секреты и реальные персональные данные не коммитить.

## Storage lab (Linux, C compiler, libzstd-dev)

```sh
go test -tags zstdlab ./...
go run -tags zstdlab ./lab/storage -corpus lab/fixtures/corpus.jsonl
```

This optional laboratory uses system libzstd via cgo, not a production storage dependency. Compare profiles on the same real corpus; fixture values are smoke only.

## Начальные компоненты установщика

```sh
go run ./cmd/olyctl doctor -path /
go run ./cmd/olyctl verify -manifest release.json -signature release.sig -public-key trusted.pub -minimum-version 1.0.0 -artifact oly.zip
```

Пример проверки требует реального подписанного артефакта и независимо доверенного публичного ключа; указанные имена не являются поставляемым релизом. Команды ничего не устанавливают. См. docs/SPRINT_01.md.
