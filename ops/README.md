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

Используйте резервную копию игровой базы и проверенный архив оператора. Владелец схемы запускает `python3 scripts/observer_catalog.py "$ZIP" | psql -X -v ON_ERROR_STOP=1` с pipefail и подключением через окружение. Импорт транзакционный, повтор одинаковых данных допустим, смена исходных XML требует отдельной схемы. Содержимое ZIP и дампы в Git не добавлять. Роль l2solo_web читает каталог и представление персонажей. Процесс observer устанавливает режим read only и получает подключение из /etc/solo-update/observer.env (root, 0600). Используйте DATABASE_URL роли панели с теми же TLS-параметрами и target_session_attrs=primary. Режим read-write конфликтует с default_transaction_read_only. При смене пароля обновляйте оба файла.

После обновления бинарника установите ops/l2world.service в /etc/systemd/system, выполните `systemctl daemon-reload` и `systemctl enable --now l2world`. При перезапуске панели systemd перезапускает также observer. Для проверки используйте `runuser -u soloapp -- curl -fsS --unix-socket /run/l2world/observer.sock http://observer/world/api/meta`. Для отката остановите и отключите l2world перед возвратом предыдущего релиза панели. Схему сохраните.

Публичный хост l2-world.etk3.xyz отдаёт только интерфейс. Запросы чтения идут с сессией через l2-admin.etk3.xyz и фиксированный список маршрутов Unix-сокета. Для входа используется существующий callback панели с возвратом на заранее заданный домен. Запасной путь на панели — /world/.

### Частные ресурсы карты

На доверенной машине выполните в новом каталоге сборки вне индекса Git. Переменная MEDIA указывает на ещё не существующий путь. LW и SOLO указывают на архивы оператора Living Worlds 0.1.27 и L2Solo tar.gz. GEO содержит распакованные файлы .l2j той же версии.

```sh
set -eu
python3 scripts/observer_media.py "$LW" "$MEDIA"
python3 scripts/observer_art.py "$SOLO" "$MEDIA"
go run ./cmd/relief "$GEO" > "$MEDIA/relief.jpg"
```

Перенесите только *.json, atlas.png, relief.jpg и logo.png с проверкой SHA-256 в /var/lib/l2world/media. Владелец root, группа soloapp, каталоги 0750, файлы 0640. Расположите пакет до обновления службы. На откате верните прежний релиз, дополнительные файлы им не читаются. Повторное развёртывание бинарника сохраняет частный пакет. Не размещайте ресурсы в публичном каталоге. При смене пакета проверяйте идентификаторы и даты версий. Слой L2Solo служит фоном и может расходиться с геометрией Interlude.

Для фильтра «Нет в C4» выполните `python3 scripts/observer_c4.py "$SOLO" > c4-items.json` в отдельном приватном каталоге. Установите файл до запуска службы в /var/lib/l2world/c4-items.json с правами root:soloapp 0640. При отсутствии файла или несовпадении SHA-256 с эталоном в c4Index только запросы сравнения вернут 503. Для интеграционного теста задайте TEST_C4_INDEX абсолютным путём к файлу вместе с TEST_OBSERVER_CATALOG временной базы. При откате предыдущая версия игнорирует файл.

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

Переменная CT0_ITEMS_JSON задаёт явный путь для обеих служб. Отсутствие явно заданного файла либо неверный SHA-256 прерывает запуск. Без переменной пути по умолчанию для игры и сайта соответственно /var/lib/l2gamedata/game/items.json и /var/lib/l2gamedata/world/items.json. Если файла по умолчанию нет, доступен прежний режим XML и PostgreSQL. На 501 один файл имеет две жёсткие ссылки внутри каталогов root:sologin и root:soloapp с правами 0750. При замене готовьте оба пути вместе до рестарта. Сверяйте JSONItems в журнале l2login и Observer JSON item index verified в l2world. При откате предыдущая версия проигнорирует пакет. Миграций нет.

Сохраняйте индекс PostgreSQL и файлы media для поиска и источников добычи. Временный каталог можно проверить через TEST_OBSERVER_CATALOG, TEST_C4_INDEX и TEST_ITEMS_JSON с тестом TestWorldSiteCatalog. Не добавляйте игровые данные в git.
