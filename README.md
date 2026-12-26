# Solo 0.3 · Go + Svelte

Серверная панель с PostgreSQL. Игрового транспорта C6, клиента и лаунчера нет. Тестовые агенты нужны только для проверки управления нагрузкой.

## Вход через Keycloak

На установленном сервере откройте http://127.0.0.1:18088 через SSH-туннель и выберите «Войти через Keycloak». Выход завершает локальную сессию панели. Общий сеанс Keycloak остаётся активным.

Для новой установки зарегистрируйте публичный OIDC-клиент l2solo-go с Authorization Code, PKCE S256 и единственным redirect URI http://127.0.0.1:18088/auth/callback. Отключите implicit, direct grants, service accounts и full scope. Экспортируйте OIDC_ISSUER с HTTPS URL realm без завершающего слеша и OIDC_ADMIN_SUBJECTS со списком sub администраторов через запятую. OIDC_OBSERVER_SUBJECTS задаёт отдельный список наблюдателей. У одной учётной записи может быть только одна роль. После изменения настроек перезапустите службу. Не добавляйте идентификаторы в Git.

По умолчанию PANEL_ORIGIN равен http://127.0.0.1:18088. При использовании HTTPS задайте внешний origin и исправьте redirect URI в Keycloak. Не записывайте query string callback в журналы. HTTP разрешён только на 127.0.0.1. Используйте доверенный компьютер, поскольку cookies привязаны к хосту и не изолированы по портам.

## Одна команда

После настройки окружения выполните `make start`. Нужны Docker Compose v2, Make и openssl. При первом запуске создаётся закрытый .env с паролем локальной БД, затем запускаются БД, миграция и приложение. Для остановки используйте docker compose stop.

Для внешней БД экспортируйте DATABASE_URL перед той же командой. Можно указать отдельный MIGRATION_URL и путь SOLO_BIN к готовому бинарнику. Если бинарника нет, будет выполнена сборка. Существующий бинарник обновляйте через make build. Для Patroni используйте выделенную БД и адреса HAProxy, например `host=proxy1.example,proxy2.example port=6432 dbname=solo user=soloapp sslmode=verify-full sslrootcert=/etc/solo/ca.crt target_session_attrs=read-write`. Пароли храните вне репозитория. До переключения проверьте доступ обоих прокси, права ролей, сертификаты и перенос данных.

## Новый Debian 13 LXC

На пустом выделенном контейнере с systemd выполните после экспорта OIDC_ISSUER и OIDC_ADMIN_SUBJECTS один раз `bash scripts/install-debian.sh ./bin/l2solo-linux-amd64` от root. Скрипт создаёт локальную базу и отдельные роли для миграций и приложения. Повторный запуск службы — `systemctl start l2solo`. Панель слушает 127.0.0.1:8088. Для доступа выполните `ssh -N -L 18088:127.0.0.1:8088 root@container` и откройте http://127.0.0.1:18088. Настройки хранятся в /etc/solo.env. Для проверки используйте systemctl status l2solo и journalctl -u l2solo. Откат первого запуска — остановить службу, сохранить БД и отключить автозапуск. Удаление БД не требуется.

## Proxmox

Создайте отдельную Linux VM с Docker Compose v2 либо PostgreSQL. Для Xeon используйте bin/l2solo-linux-amd64 (v1), для ARM64 — bin/l2solo-linux-arm64. Сборку и загрузку образов выполните до отключения интернета. Не подключайте существующую игровую БД.

### Запуск из исходников

Выполните `make start` для Compose или `make build` и затем `DATABASE_URL="host=/var/run/postgresql dbname=solo_lab sslmode=disable" make start` для подготовленной локальной БД. Для отдельного процесса с внешним PostgreSQL используются LISTEN и PANEL_ORIGIN. Переменные OIDC должны быть экспортированы в окружении. Для остановки используйте SIGTERM.

### Подключение

Для LXC используйте туннель выше. Для Compose на VM используйте `ssh -N -L 18088:127.0.0.1:18088 user@vm`. Не публикуйте HTTP наружу. При первом входе снимите паузу и нажмите «Применить». Настройки обновляются раз в секунду, панель опрашивает API каждые две секунды. В конфликте версий нажмите «Сбросить» и проверьте значения. Состояние курьеров и счётчики хранятся в памяти.

Доступность процесса проверяет /healthz, чтение БД — /readyz. Для /metrics и API требуется сеанс панели. См. api/openapi.yaml.

### Копирование и откат

```sh
umask 077
docker compose exec -T db pg_dump -U postgres -Fc solo > solo.dump
docker compose exec -T db createdb -U postgres solo_restore
docker compose exec -T db pg_restore -U postgres -e -d solo_restore < solo.dump
docker compose exec -T db psql -U postgres -d solo_restore -c 'TABLE settings'
```

Для обычного PostgreSQL выполните те же утилиты напрямую с именами своих БД. Сверьте также changes. Делайте копию перед обновлением. При откате остановите запись, запустите предыдущий бинарник с восстановленной отдельной базой, проверьте readiness и историю. Записи после копии в ней отсутствуют. Миграция Down удаляет обе таблицы.

## Разработка

Go 1.26.10, Node 24+, sqlc 1.31.1 и golangci-lint 2.11.3. После изменения SQL выполните sqlc generate. Команда make check пересобирает frontend, затем запускает сборку, форматирование, vet, тесты, race и линтер. Далее make linux. Для TestPostgres задайте TEST_DATABASE_URL на новую пустую тестовую БД и выполните go test -race -count=1 ./cmd/l2solo. После теста остаётся таблица версий Goose. CI создаёт отдельную БД в контейнере.

См. [журнал](docs/PROGRESS.md), [аудит](docs/AUDIT.md), [план](docs/ROADMAP.md) и [исходное ТЗ](docs/SPEC.md).
