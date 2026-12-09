# AIONET — установка одной командой на выделенный VPS

Статус: реализация закрытого установочного сценария. Полный запуск на чистом сервере ещё не выполнен. Не используйте для публичного запуска, коммерческих платежей или внешнего AI до прохождения RELEASE_GATE.md.

## Что подготовить

- Чистый выделенный Debian/Ubuntu VPS с systemd, SSH и проверенным внешним сетевым периметром. Не использовать поверх действующей установки: существующие /opt/oly, /etc/oly или /var/lib/oly-index блокируют этот сценарий.
- Доверенный checkout со скриптами install_server.py и install_profile.py; независимо доверенные olyctl, подписанный ZIP, manifest, signature и публичный ключ. Файлы и все каталоги до корня должны принадлежать root и быть недоступны для записи посторонним. Не запускайте непроверенный бинарник или скрипт из скачанного архива от root. Полная сборка/подпись описана в SPRINT_01_PACKAGE_SIGN.md, но текущий go.sum отсутствует и готовый подписанный архив ещё не получен.
- Поддерживаемые и предварительно проверенные пакеты PostgreSQL, Manticore (native auth, морфология), openssl, nginx, nftables, Python и др. При необходимости --install-packages использует только уже настроенные доверенные APT-репозитории и заранее проверенный /usr/sbin/policy-rc.d с запретом пакетного старта. Не импортирует ключи и не меняет глобальный firewall или SSH.
- Явно указать действующую major-версию PostgreSQL, работающий DNS-резолвер на loopback и все CIDR собственной инфраструктуры: публичные IP VPS, внутренние сети, адреса сервисов, metadata и другие защищаемые диапазоны. Не подставлять условные значения в рабочую конфигурацию; встроенный Go и nftables denylist сохраняется.

## Одна команда

Пример формы команды с условными данными (пути, версии, CIDR и resolver заменить проверенными реальными значениями):

```sh
sudo /usr/bin/python3 -I /root/aionet/scripts/install_server.py \
  --ctl /root/release/olyctl \
  --artifact /root/release/aionet-1.0.0.zip \
  --manifest /root/release/manifest.json \
  --signature /root/release/release.sig \
  --public-key /root/release/trusted.pub \
  --minimum-version 1.0.0 \
  --postgres-version 17 \
  --dns-resolver 127.0.0.53 \
  --blocked-prefix 192.0.2.10/32 \
  --confirm-fresh-private-host
```

При подготовленных APT-источниках и проверенной deny-start policy можно добавить --install-packages. Дополнительные --blocked-prefix передаются повторно. 192.0.2.10/32 — документационный IP, не реальный адрес сервера. 127.0.0.53 — пример, у Debian может быть иной локальный resolver. Установщик проверяет корректность, но не доказывает полноту защищаемых CIDR или доступность DNS.

Последовательность: проверка/активация подписанного ZIP -> опционально пакеты -> bootstrap -> отдельный TLS PostgreSQL -> SQL миграции и роли -> четыре конфигурации ядра, fetch token и пароль оператора -> отдельный аутентифицированный Manticore -> подготовка локального TLS -> ядро и админка с HTTP-проверками. Ошибка останавливает цепочку; частично созданное состояние сохраняется для диагностики. Установка не является общей атомарной транзакцией хоста. Автоматического enable-on-boot пока нет.

## Вход после успешной установки

На компьютере оператора создать SSH-туннель (USER и SERVER заменить своими):

```sh
ssh -N -L 8090:127.0.0.1:8090 -L 8080:127.0.0.1:8080 USER@SERVER
```

- Админка: http://127.0.0.1:8090/ — operator; пароль генерируется, хранится только в root-only /etc/oly/secrets/source-admin/ui_password. Получить по защищённому SSH, не отправлять в чат и не размещать в журнале. Service credentials предоставляются systemd.
- Поиск: http://127.0.0.1:8080/ — главная, форма, выдача, справка, приватность. Это внешний интерфейс продукта, пока только закрытый предпросмотр; доступ из интернета не открыт.
- Источники, модерация Webmaster, задания индексации и история политики доступны в админке. Разрешение обхода и начальный seed делаются отдельно после проверки прав. Пустой индекс после установки нормален.
- /ops требует актуального защищённого снимка инфраструктуры, см. A12_HANDOFF.md; автоматического сбора снимков нет. Опциональные функции (почта, AI, платежи, карты, коммерческий API и др.) требуют дополнительных настроек/лицензий/секретов и отдельной приёмки; не включаются автоматически. Не проксировать админку через публичный Nginx.

## Производительность и безопасность

Прежний профиль перестраивал query map/sequence/phrases на каждый найденный документ. Новый профиль собирает их один раз на ветку запроса, использует 32-битные маски покрытия, сохраняет прежний результат; лимит Parse — 24 слова, fallback для внутренних нестандартных вызовов. В изолированном тесте 100 синтетических документов медианы 3 запусков: 0.527 -> 0.428 мс (−18.8%), 82400 -> 50152 B (−39.1%), 1200 -> 410 аллокаций (−65.8%). Это только стадия лексического перерасчёта, не реальный QPS, P95 или весь индекс. Подтверждено равенство оценок на 2000 seeded тестах и крайних случаях; Go race/vet на изолированном пакете, не полная компиляция.
 
Защищённые CIDR и DNS передаются до старта egress, админка выделена в отдельный systemd/SQL identity без прямой правки corpus; случайный пароль, loopback, Basic auth, CSRF и существующие ограничения. Проверки startup требуют 401 без пароля/с неправильным паролем, 200 с действующим паролем, 200 главной/поиска/CSS. При сбое стоп админки и остальных запущенных служб, сокет до fetch-агента; egress-правила сохраняются. Это проверки в коде; фактическая работа firewall, SQL прав, systemd, DB и браузера на VPS не проверена.

Дизайн: крупная жёлтая поисковая строка, светлый/тёмный режим, собственный знак AIONET, выдача слева на широком экране, адаптивные отступы и мобильная кнопка. Никаких внешних шрифтов или JS в этом изменении. Chromium fixture: 20 комбинаций ширины 320–1920 и темы, без горизонтального overflow. Полный Go template/rendering не тестирован.

Остаётся: получить проверенный go.sum, Go 1.26 и собрать релиз; выполнить подписанную чистую установку на VPS, проверку всех ролей и сетевых ограничений, загрузку разрешённого корпуса, интеграционные, нагрузочные и security tests. Только потом отдельная активация публичного HTTPS. Не заявляется готовность всего продукта, коммерческого запуска или отсутствие уязвимостей.


Security update: readiness now requires the actual /readyz HTTP 204 contract. Operator console rejects forwarded headers and non-loopback connections; use direct SSH tunnel, not a public proxy. Runtime DB profile requires explicit CA and database aionet, and no role memberships. Secret files must be root/service-owned, mode 0600 or stricter, not linked. New migration 0070 removes direct AI runtime ledger privileges; stop AI runtime before applying migration and deploying the matching binary. Full server acceptance still pending. See SECURITY_HARDENING.md.

Final pre-production correction: new /opt/aionet, releases, /etc/oly, examples and nginx directories get mode 0755 even under umask 077; secrets remain 0700. Existing unexpected directory permissions are refused; do not recursively chmod a partial install. Current installer checks complete minimum asset set and contiguous core migrations through 0070 before activation. Stop the dedicated oly-index.service before release activation/rollback. All core units are rechecked before successful startup receipt. No actual VPS acceptance yet. See FINAL_PREPRODUCTION_AUDIT.md.


Startup follow-up: the installer checks ports 8080, 8090, 9308, 55432 before activation and reports the failed stage without child secrets. The signed payload must contain startup_preflight.py. Open /status inside the authenticated operator console for policy readiness and trusted snapshot data. /ops remains manual snapshot collection with actual infrastructure costs; missing/stale data is shown explicitly. Existing /etc/oly/ops mode 0700 from an earlier partial setup requires reviewed correction, never automatic widening. User ID and SMTP are not activated by this private core installer. Full clean-host and production acceptance remain pending.
