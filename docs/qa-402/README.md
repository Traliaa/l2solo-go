# QA · квест №402 и охота пяти персонажей

Начни со [сводки за три окна одного процесса](qa_pilot.md) на 2d233da. Сверь изменения в текущей main с этой версией. [Контекст](../HANDOFF_LEVEL50.md) · [ТЗ](../LEVEL50_TASKS.md).

## Первый случай

Human остался с одним ожерельем. В [оригинальном onKill](scripts/quests/Q00402_PathOfTheHumanKnight/Q00402_PathOfTheHumanKnight.java#L403) при активном квесте и метке 1168 каждое зачтённое убийство 20775 даёт 1169 до 10 штук. [Двадцать точек спавна](spawns/Others/19_21.xml#L96-L115) показывают возможные позиции. Проверь выбор доступной цели, сохранение счётчика и потерю видимости отдельно. В [Go](../../internal/interlude/world_qa_hunt.go) проверка protected ограничивает повторный выбор зоны. Удалять эту защиту на основании одного журнала нельзя.

## Состав

Из предоставленного L2-Living-Worlds-0.1.27-patch.zip взяты [каталог №402](scripts/quests/Q00402_PathOfTheHumanKnight/) с Java и 50 исходными HTML, 19 полных файлов спавнов из dist/game/data и [LICENSE](LICENSE) из корня патча. Уведомление L2jMobius сохранено в Java. Сверка из этой папки — `shasum -a 256 -c SHA256SUMS`. Файлы предназначены для анализа. Пакет неполный, не подставляй его вместо данных сервера.

## Spawns

Включены все XML с ID из addTalkId и addKillId квеста, а также с last_npc из сводки. Числа отражают количество элементов npc в файлах.

| ID | Всего | XML и число записей |
|---|---:|---|
| 20024 | 9 | [Others/18_24.xml](spawns/Others/18_24.xml) × 9 |
| 20027 | 4 | [Others/18_23.xml](spawns/Others/18_23.xml) × 1, [Others/18_24.xml](spawns/Others/18_24.xml) × 3 |
| 20030 | 22 | [Others/17_22.xml](spawns/Others/17_22.xml) × 11, [Others/17_23.xml](spawns/Others/17_23.xml) × 11 |
| 20038 | 81 | [Others/17_20.xml](spawns/Others/17_20.xml) × 10, [Others/17_21.xml](spawns/Others/17_21.xml) × 3, [Others/17_22.xml](spawns/Others/17_22.xml) × 3, [Others/17_23.xml](spawns/Others/17_23.xml) × 16, [Others/18_20.xml](spawns/Others/18_20.xml) × 45, [Others/18_22.xml](spawns/Others/18_22.xml) × 1, [Others/18_23.xml](spawns/Others/18_23.xml) × 3 |
| 20043 | 94 | [Others/17_20.xml](spawns/Others/17_20.xml) × 23, [Others/17_21.xml](spawns/Others/17_21.xml) × 19, [Others/17_22.xml](spawns/Others/17_22.xml) × 1, [Others/17_23.xml](spawns/Others/17_23.xml) × 18, [Others/18_20.xml](spawns/Others/18_20.xml) × 3, [Others/18_22.xml](spawns/Others/18_22.xml) × 3, [Others/18_23.xml](spawns/Others/18_23.xml) × 3, [Others/19_20.xml](spawns/Others/19_20.xml) × 24 |
| 20045 | 45 | [Others/18_21.xml](spawns/Others/18_21.xml) × 45 |
| 20049 | 22 | [Others/19_20.xml](spawns/Others/19_20.xml) × 22 |
| 20050 | 59 | [Others/17_21.xml](spawns/Others/17_21.xml) × 19, [Others/17_23.xml](spawns/Others/17_23.xml) × 6, [Others/18_21.xml](spawns/Others/18_21.xml) × 15, [Others/18_22.xml](spawns/Others/18_22.xml) × 6, [Others/18_23.xml](spawns/Others/18_23.xml) × 7, [Others/19_22.xml](spawns/Others/19_22.xml) × 6 |
| 20103 | 7 | [TalkingIsland/TalkingIslandMonsters.xml](spawns/TalkingIsland/TalkingIslandMonsters.xml) × 7 |
| 20106 | 7 | [TalkingIsland/TalkingIslandMonsters.xml](spawns/TalkingIsland/TalkingIslandMonsters.xml) × 7 |
| 20108 | 4 | [TalkingIsland/TalkingIslandMonsters.xml](spawns/TalkingIsland/TalkingIslandMonsters.xml) × 4 |
| 20404 | 9 | [Others/21_25.xml](spawns/Others/21_25.xml) × 9 |
| 20775 | 20 | [Others/19_21.xml](spawns/Others/19_21.xml) × 20 |
| 27024 | 8 | [Others/19_22.xml](spawns/Others/19_22.xml) × 8 |
| 30031 | 1 | [TalkingIsland/TalkingIslandNPCs.xml](spawns/TalkingIsland/TalkingIslandNPCs.xml) × 1 |
| 30037 | 1 | [Gludin/GludinVillageNPCs.xml](spawns/Gludin/GludinVillageNPCs.xml) × 1 |
| 30039 | 1 | [TalkingIsland/TalkingIslandNPCs.xml](spawns/TalkingIsland/TalkingIslandNPCs.xml) × 1 |
| 30289 | 1 | [Gludio/GludioNPCs.xml](spawns/Gludio/GludioNPCs.xml) × 1 |
| 30311 | 1 | [TalkingIsland/TalkingIslandNPCs.xml](spawns/TalkingIsland/TalkingIslandNPCs.xml) × 1 |
| 30332 | 1 | [Gludio/GludioNPCs.xml](spawns/Gludio/GludioNPCs.xml) × 1 |
| 30379 | 1 | [Gludin/GludinVillageNPCs.xml](spawns/Gludin/GludinVillageNPCs.xml) × 1 |
| 30417 | 1 | [Gludin/GludinVillageNPCs.xml](spawns/Gludin/GludinVillageNPCs.xml) × 1 |
| 30570 | 1 | [OrcTerritory/OrcVillageNPCs.xml](spawns/OrcTerritory/OrcVillageNPCs.xml) × 1 |
| 30653 | 1 | [Others/19_24.xml](spawns/Others/19_24.xml) × 1 |
