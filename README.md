# Solo 0.2 · Go + Svelte

Серверная панель с PostgreSQL. Игрового транспорта C6, клиента и лаунчера нет. Тестовые агенты нужны только для проверки управления нагрузкой.

## Одна команда

Из корня выполните `make start`. Нужны Docker Compose v2, Make и openssl. При первом запуске создаётся закрытый .env, затем запускаются БД, миграция и приложение. Вход на http://127.0.0.1:8080 по ADMIN_TOKEN из .env. Для остановки используйте docker compose stop.

Для внешней БД экспортируйте DATABASE_URL и ADMIN_TOKEN перед той же командой. Можно указать отдельный MIGRATION_URL и путь SOLO_BIN к готовому бинарнику. Если бинарника нет, будет выполнена сборка. Существующий бинарник обновляйте через make build. Для Patroni используйте выделенную БД и адреса HAProxy, например `host=proxy1.example,proxy2.example port=6432 dbname=solo user=soloapp sslmode=verify-full sslrootcert=/etc/solo/ca.crt target_session_attrs=read-write`. Пароли храните вне репозитория. До переключения проверьте доступ обоих прокси, права ролей, сертификаты и перенос данных.

## Новый Debian 13 LXC

На пустом выделенном контейнере с systemd выполните один раз `bash scripts/install-debian.sh ./bin/l2solo-linux-amd64` от root. Скрипт создаёт локальную базу и отдельные роли для миграций и приложения. Повторный запуск службы — `systemctl start l2solo`. Панель слушает 127.0.0.1:8088. Для доступа выполните `ssh -N -L 18088:127.0.0.1:8088 root@container` и откройте http://127.0.0.1:18088. Токены хранятся на контейнере в /etc/solo.env. Для проверки используйте systemctl status l2solo и journalctl -u l2solo. Откат первого запуска — остановить службу, сохранить БД и отключить автозапуск. Удаление БД не требуется.

## Proxmox

Создайте отдельную Linux VM с Docker Compose v2 либо PostgreSQL. Для Xeon используйте bin/l2solo-linux-amd64 (v1), для ARM64 — bin/l2solo-linux-arm64. Сборку и загрузку образов выполните до отключения интернета. Не подключайте существующую игровую БД.

### Запуск из исходников через Compose

Из каталога проекта в новой VM один раз создайте .env. Не перезаписывайте файл при обновлении.

```sh
(umask 077; set -C; printf 'DB_PASSWORD=%s\nADMIN_TOKEN=%s\nOBSERVER_TOKEN=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > .env)
docker compose config -q
docker compose up -d --build
docker compose ps -a
```

Контейнер migrate должен завершиться с кодом 0. Внешний порт меняется через PORT. БД не публикуется. В лабораторном Compose приложение имеет права владельца БД postgres. Перед общим доступом отделите роль мигратора и выдайте приложению только SELECT и UPDATE settings, SELECT и INSERT changes.

### Отдельный бинарник

В новой пустой базе с владельцем, совпадающим с локальным пользователем PostgreSQL, на Linux с peer-аутентификацией:

```sh
createdb solo_lab
export DATABASE_URL="host=/var/run/postgresql dbname=solo_lab sslmode=disable"
export ADMIN_TOKEN="$(openssl rand -hex 32)"
export OBSERVER_TOKEN="$(openssl rand -hex 32)"
export LISTEN=127.0.0.1:8080
./bin/l2solo-linux-amd64 migrate
./bin/l2solo-linux-amd64 all
```

Сохраните секреты в защищённом окружении службы для следующих запусков. Для удалённой БД укажите свой DSN. Завершение через SIGTERM. Запуск и перезапуск поручите systemd или Compose. Команда admin обслуживает только панель, benchmark запускается отдельно без БД.

### Подключение

С рабочей машины выполните `ssh -N -L 18080:127.0.0.1:8080 user@vm` с адресом своей VM. Откройте http://127.0.0.1:18080 и введите значение ADMIN_TOKEN. OBSERVER_TOKEN даёт только чтение. Не публикуйте HTTP наружу. При первом входе снимите паузу и нажмите «Применить». Настройки обновляются раз в секунду, панель опрашивает API каждые две секунды. В конфликте версий нажмите «Сбросить» и проверьте значения. Состояние курьеров и счётчики хранятся в памяти.

Доступность процесса проверяет /healthz, чтение БД — /readyz. Для /metrics и API нужен Authorization Bearer. См. api/openapi.yaml.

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
