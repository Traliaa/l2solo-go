# Автоматическое обновление Solo

Ветка main задаёт рабочую версию. Право пушить в неё даёт возможность
менять код, работающий от имени игровых служб и панели. Ограничьте запись
доверенными участниками. GitHub не получает доступ к SSH, БД или Keycloak.

После push workflow check собирает Go с встроенным Svelte. После тестов
задача deploy публикует SHA-256 в имени задания. Зелёный статус означает
допуск к установке. Результат установки виден в journalctl -u solo-update
и readlink /opt/solo-deploy/releases/current на узле.

Таймер проверяет Actions раз в три минуты. Он берёт только текущую вершину
main после успешного push в исходный репозиторий. PR и устаревшие сборки
пропускаются. Пока есть подключения к игре или логину, установка ждёт.
Сборка идёт от solo-build. После сверки байтов с Actions и проверки
резервной копии контроллер переключает общую ссылку, перезапускает
l2login, l2panel-web и l2solo, проверяет процессы, оба readyz, статус
игры и начало двух протоколов. При ошибке возвращает предыдущую версию.
Для сохранения входа при перезапуске задайте StateDirectory=l2panel-web и StateDirectoryMode=0700 в секции [Service] панели. Панель хранит зашифрованные записи в подкаталоге .oidc-sessions. Первый запрос после смены процесса требует доступного Keycloak. Без STATE_DIRECTORY сессии остаются в памяти. Запускайте один экземпляр панели.

## Подготовка узла

* Установить Go из go.mod и Node из check.yml в /opt/solo-deploy/{go,node}.
  Создать системного пользователя solo-build с домом /var/cache/solo-build.
  Локальный кеш модулей goproxy необязателен. Нужен исходящий HTTPS.
* Скопировать проверенный update.py в /opt/solo-deploy, оба unit в
  /etc/systemd/system. Контроллер и настройки принадлежат root. Обновлять
  их отдельно после проверки. Создать releases и /var/backups/solo-update
  (последний с правами 0700). В releases создать каталог legacy со ссылками
  на исходные программы по именам служб и ссылку current на legacy.
  В ExecStart служб указать releases/current/имя-службы с прежними аргументами.
* В /etc/solo-update/address записать IPv4 для панели и игры. В backup
  установить закрытый исполняемый скрипт, выводящий pg_dump -Fc именно
  рабочей базы. Доступ к Patroni через два HAProxy с проверкой CA
  и target_session_attrs=read-write. Пароли хранить только на узле.
* После проверки схемы и локальных данных записать в /etc/solo-update/schema
  вывод команды из корня проверенного дерева
  `PYTHONPATH=ops python3 -c 'from pathlib import Path; import update; print(update.schema(Path(".")))'`.
  Контроллер блокирует изменения миграций и импортера до проверки совместимости.
  Он не запускает SQL из репозитория и не обновляет приватные файлы данных.
* Создать /etc/solo-update/enable, выполнить systemctl daemon-reload и
  systemctl enable --now solo-update.timer. Для паузы убрать enable и
  остановить таймер. Для ручного отката после окончания задания вернуть
  current на предыдущий каталог и перезапустить три службы.
  Данные автоматически не откатываются. После разбора сбоя для повтора
  того же коммита убрать маркер releases/failed. Хранятся семь последних
  копий обновлений и предыдущая рабочая версия.

### World Observer

Observer загружает справочники до открытия сокета. Задайте одинаковые CT0_DATAPACK, CT0_REQUIRE_JSON=1 и CT0_ITEMS_JSON для l2login и l2world по [плану перехода](../docs/SHARED_JSON_PREFLIGHT.md). При обновлении сначала подготовьте пакет и окружение. При первом включении выбора мира и на чистой базе после игровых миграций владелец выполняет `psql -X -v ON_ERROR_STOP=1 -f scripts/observer_state.sql`. Роли l2solo_web нужен SELECT на представление героев и поля каталога серверов из этого скрипта. Без DATABASE_URL работает общий каталог, выбор мира недоступен. Процесс observer устанавливает режим read only и получает подключение из /etc/solo-update/observer.env (root, 0600). Используйте DATABASE_URL роли панели с теми же TLS-параметрами и target_session_attrs=primary. Режим read-write конфликтует с default_transaction_read_only. При смене пароля обновляйте оба файла.

После обновления бинарника установите ops/l2world.service в /etc/systemd/system, выполните `systemctl daemon-reload` и `systemctl enable --now l2world`. При перезапуске панели systemd перезапускает также observer. Для проверки используйте `runuser -u soloapp -- curl -fsS --unix-socket /run/l2world/observer.sock http://observer/world/api/meta`. Для отката остановите и отключите l2world перед возвратом предыдущего релиза панели. Схему сохраните.

Публичный хост l2-world.etk3.xyz отдаёт только интерфейс. Запросы чтения идут с сессией через l2-admin.etk3.xyz и фиксированный список маршрутов Unix-сокета. Для входа используется существующий callback панели с возвратом на заранее заданный домен. Запасной путь на панели — /world/.

### Частные ресурсы карты

На доверенной машине выполните в новом каталоге сборки вне индекса Git. Переменная MEDIA указывает на ещё не существующий путь. LW и SOLO указывают на архивы оператора Living Worlds 0.1.27 и L2Solo tar.gz. GEO содержит распакованные файлы .l2j той же версии.

```sh
set -eu
python3 scripts/observer_media.py --definitions "$CT0_DATAPACK" "$LW" "$MEDIA"
python3 scripts/observer_art.py "$SOLO" "$MEDIA"
python3 scripts/observer_icons.py --definitions "$CT0_DATAPACK" "$LW" "$MEDIA/icons.json" "$MEDIA-missing.csv"
go run ./cmd/relief "$GEO" > "$MEDIA/relief.jpg"
```

Перенесите только *.json, atlas.png, relief.jpg и logo.png с проверкой SHA-256 в `$CT0_DATAPACK/media`. Владелец root, группа soloapp, каталоги 0750, файлы 0640. Расположите пакет до обновления службы. На откате верните прежний релиз, дополнительные файлы им не читаются. Повторное развёртывание бинарника сохраняет частный пакет. Не размещайте ресурсы в публичном каталоге. При смене пакета проверяйте идентификаторы и даты версий. Слой L2Solo служит фоном и может расходиться с геометрией Interlude.

Для фильтра «Нет в C4» выполните `python3 scripts/observer_c4.py "$SOLO" > c4-items.json` в отдельном приватном каталоге. Установите файл до запуска службы в `$CT0_DATAPACK/c4-items.json` с правами root:soloapp 0640. При отсутствии файла или несовпадении SHA-256 с эталоном в c4Index только запросы сравнения вернут 503. Для интеграционного теста задайте TEST_C4_INDEX абсолютным путём к файлу вместе с TEST_OBSERVER_JSON приватного пакета. При откате предыдущая версия игнорирует файл.

### Общий справочник предметов Interlude

Из корня проекта соберите приватный пакет для Living Worlds 0.1.27. Переменная CT0_DATAPACK указывает на каталог с data. Для Windows используйте перенаправление stdout в cmd.exe без изменения кодировки.

```sh
mkdir -p bin
go run ./cmd/itempack > bin/items.json
python3 scripts/verify_items.py "$CT0_DATAPACK" bin/items.json
export CT0_ITEMS_JSON="$PWD/bin/items.json"
go run ./cmd/ct0check
TEST_CT0_0127="$CT0_DATAPACK" go test -race -count=1 -run TestJSONItemParity ./internal/interlude
```

Переменная CT0_ITEMS_JSON задаёт явный путь для обеих служб. Для Observer без этой переменной используется items.json в CT0_DATAPACK. Укажите полный путь обеим службам. Ошибка чтения или проверки SHA-256 прерывает запуск. Проверяйте JSONItems в журнале l2login и Observer JSON catalog ready в l2world. Для TestWorldSiteCatalog задайте TEST_OBSERVER_JSON, TEST_C4_INDEX и при необходимости TEST_ITEMS_JSON. Игровые данные в Git не добавлять.

### Выбор мира в World Observer

После проверки прав обновите игровые процессы Interlude, затем l2world и l2panel-web. При подхвате старых процессов супервизором новые обработчики в них не появятся. Запланируйте перезапуск каждого мира с учётом отключения игроков. Проверьте ответы servers, snapshot, actors, heroes через /world/api/ с сессией наблюдателя и server_id каждого запущенного мира. Для отката верните прежние бинарники, схема остаётся 056.

Для 7777–7781 нужны свободные локальные TCP 18100–18104 соответственно. Проброс и внешний доступ запрещены. Если порт занят, игра продолжит работать, а в журнале появится world observer unavailable. Проверьте владельца порта перед перезапуском.
