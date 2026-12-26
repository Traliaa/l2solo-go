# Аудит L2Solo
Изучен [снимок a09aef1](https://github.com/pmbstyle/L2Solo/tree/a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e) через отдельный sparse checkout src, config, docs и корневых файлов. Статический анализ без запуска. AGENTS.md и ROADMAP.md в дереве не найдены.

* README описывает C4, локальный режим, 1700+ ботов и beta. Это заявление автора. Одновременная работа 100 игроков не подтверждена.
* src/NodeL2.js загружает Global, запускает сбор метрик и координирует доступ к паре БД. Database.js использует node:sqlite DatabaseSync. Выделены HistoryWorker, DatabaseCheckpointWorker и WorldObserver. Синхронный SQL в цикле мира может увеличить задержки. Глобальный invoke затрудняет изоляцию зависимостей.
* AuthenticationServer и GameServer разделены логически. Общий Packet/Frame.js контролирует длину, Receive и Send отделены. См. PROTOCOL_C6.md.
* GameServer/Bot/BotAI.js объединяет выбор действий, роли, лечение, торговлю, перемещения, групповую тактику, реакции на присутствие игроков и детализацию AI. Population отвечает за состав, BotSession за сессию. Разделяем планирование и применение действий, сохраняем возможность работы без модели.
* В дереве data обнаружены 352 JSON, 485 BMP, 321 HTML, два CSV и один HTM. Форматы определены по расширениям, содержимое и права по каждому файлу не проверены. Перенос без изменений не запланирован. Для собственных наборов нужны версия схемы, происхождение, проверка ссылок, координат и уникальности до публикации.

## Интерфейсы C4
Проверен [config/default.ini](https://github.com/pmbstyle/L2Solo/blob/a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e/config/default.ini) совместно с src/Server.js и src/WorldObserver/WorldObserverServer.js.

|Сервис оригинала|Привязка|Назначение|
|---|---|---|
|AuthServer|0.0.0.0:2106 TCP|Вход|
|GameServer|0.0.0.0:7777 TCP|Игровое соединение. Адрес для клиента задаётся отдельно через advertisedHostname|
|WorldObserver|127.0.0.1:8088 HTTP|Панель и API|

Из наблюдаемых путей WorldObserver — /observer/api/snapshot, /observer/api/world/status, /observer/api/world/bootstrap, /observer/api/characters/search, /observer/api/clans/wars, /observer/api/sieges, /observer/api/market. Они относятся к наблюдению за C4. В нашей панели собственный контракт api/openapi.yaml. На LXC используется локальный HTTP 8088. Вход и игровой транспорт отсутствуют. Не открывать 2106 и 7777 под фиктивные слушатели.

## Сравнение серверных проектов
По [README L2Solo](https://github.com/pmbstyle/L2Solo) исходный проект ориентирован на C4. Для собственного мира взяли за ориентир разделение проверки аккаунта и обработки игровых действий. В Go проверка пароля остаётся в internal/login, сетевой цикл в cmd/l2solo/game.go, правила мира в internal/world. Пока они вызываются в одном процессе.

[Living Worlds](https://github.com/Teravibes/L2-Living-Worlds/tree/485ebb43d461f51b68bc9f929073df6ea6988442) описывает одиночный режим на L2J Mobius CT 0 Interlude. В дереве есть [LoginServer.java](https://github.com/Teravibes/L2-Living-Worlds/blob/485ebb43d461f51b68bc9f929073df6ea6988442/L2J_Mobius_CT_0_Interlude%20github/java/org/l2jmobius/loginserver/LoginServer.java) и [GameServer.java](https://github.com/Teravibes/L2-Living-Worlds/blob/485ebb43d461f51b68bc9f929073df6ea6988442/L2J_Mobius_CT_0_Interlude%20github/java/org/l2jmobius/gameserver/GameServer.java). В [LICENSE](https://github.com/Teravibes/L2-Living-Worlds/blob/main/LICENSE) опубликован текст GPLv3. Проверены описание и наличие файлов. Проект не собирался, подключение клиента и нагрузка не проверялись. Код и данные этих проектов в локальный мир не включены.
