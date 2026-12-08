# AIONET

Независимая поисковая экосистема AIONET.

Публичный бренд — AIONET. Имена существующих Go-модулей, CLI, схем, cookie и протокольных идентификаторов сохранены для совместимости; это не отдельный продукт. Разработка S0–S19 напрямую в main, без CI/Actions. VPS до 5000 ₽/мес.

## Обязательная архитектурная модернизация A1–A13

[Resource-Efficient Search Engine — дополнение к ТЗ](docs/RESOURCE_EFFICIENT_SEARCH.md): SmartCrawler, AIONET Sync, CompactIndex, сменные движки, компактные очереди и SiteRank, Resource Governor, защита и мониторинг. Бюджет 3–5 тыс. ₽/мес, экспериментальная цель 10–20 млн полезных документов; не измеренный результат. Спринты S0–S19 сохраняются. Следующий обязательный этап — полная сборка и фактическая приёмка A1/S0, затем зависимых спринтов. Статусы и условия приёмки в ROADMAP.md, STATUS.md и docs/RELEASE_GATE.md.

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

## Текущая сборка и эксплуатационная приёмка

**Production gate закрыт.** Все 33 спринта S0–S19/A1–A13 имеют начальные реализации; 0 прошли полную приёмку. Это не означает завершённость всех функций. Требуется Linux, поддерживаемый исправляемый Go 1.26+, C compiler/libzstd-dev, Node и Python. Полная сборка ещё не подтверждена. На доверенной машине с сетью сначала разрешить и проверить зависимости (go mod tidy, review go.mod/go.sum), зафиксировать lockfile, затем выполнить:

```sh
bash scripts/verify-local.sh
python3 scripts/migrate.py --plan
python3 scripts/migrate.py --plan --maps
```

Скрипт проверки откажется работать без go.sum. Миграции не применяются без явного --apply, отдельной private PGSERVICEFILE и подтверждённого окна обслуживания. Не запускать на рабочей БД без backup и staging-проверки. Сервисные профили в deploy/ предназначены для закрытого стенда, не публичного запуска. Seed importer допускает только заранее разрешённые origins. Для SSR-нагрузочного теста имеется scripts/load_search.py (только loopback).

Актуальная приёмка и незавершённые функции: [docs/RELEASE_GATE.md](docs/RELEASE_GATE.md). Локальные доказательства: [docs/VERIFICATION_RELEASE_TOOLS.md](docs/VERIFICATION_RELEASE_TOOLS.md). Разработка напрямую в main, без CI/Actions.

## S19 — подготовка релиза

[Проверка комплекта доказательств релиза и бюджета первого месяца](docs/S19_HANDOFF.md). Скрипт `scripts/release_review.py` только проверяет согласованность файлов, не разрешает запуск. Требуется подписанный релиз, независимая проверка доказательств и полноценная серверная приёмка.

## Установка на выделенный VPS одной командой (закрытый стенд)

Единая точка входа: `scripts/install_server.py`. Проверяет и активирует подписанный ZIP, при явном разрешении устанавливает пакеты из заранее проверенных APT-репозиториев, затем запускает PostgreSQL, Manticore, ядро поиска, краулер и закрытую админ-панель. Обязательны защищаемые CIDR и работающий локальный DNS-резолвер. Проверяет HTTP-поиск и отрицательные/положительные сценарии входа оператора перед успешным отчётом. Инструкция: [docs/INSTALL_SERVER.md](docs/INSTALL_SERVER.md). Это реализация установщика, а не уже собранный/проверенный релиз. Публичный интернет-доступ закрыт до полной приёмки.
