# 501 — обезличенная сводка QA

**Дата:** 30.12.2026 UTC.

**SHA:** `2d233dab7fc4283ca39bec5bf0d6bc74bda1238b`

**Период:** 17:49:09–18:04:09 UTC, три полных пятиминутных окна одного процесса. SHA относится к этому периоду.

## Исходное состояние — 17:49:09 UTC

| QA | Ур. | XP | Класс | Квест / этап | Собрано | Accepted |
|---|---:|---:|---:|---:|---:|---:|
| Human | 19 | 744934 | 0 | 402/1 | 1 | 1 |
| Elf | 19 | 763378 | 18 | 406/1 | 1 | 0 |
| DarkElf | 20 | 911185 | 31 | 410/1 | 1 | 0 |
| Orc | 9 | 31700 | 44 | 0/0 | 0 | 0 |
| Dwarf | 15 | 322361 | 53 | 0/0 | 0 | 0 |

На старте у всех `last_npc=0`, `reason=progress`, `attempt=0`, `stop=false`.

## Три окна наблюдения

| QA | Время UTC | Ур. | XP | NPC | Собрано | Reason | Попытка | Stop | Recovery |
|---|---|---:|---:|---:|---:|---|---:|---|---|
| Human | 17:54:09 | 19 | 744934 | 20775 | 1 | no_progress | 1/3 | Нет | protected |
| Human | 17:59:09 | 19 | 744934 | 20775 | 1 | no_progress | 2/3 | Нет | protected |
| Human | 18:04:09 | 19 | 744934 | 20775 | 1 | no_progress | 3/3 | Да | — |
| Elf | 17:54:09 | 19 | 763378 | 20045 | 1 | no_progress | 1/3 | Нет | protected |
| Elf | 17:59:09 | 19 | 763378 | 20045 | 1 | no_progress | 2/3 | Нет | protected |
| Elf | 18:04:09 | 19 | 763378 | 20045 | 1 | no_progress | 3/3 | Да | — |
| DarkElf | 17:54:09 | 20 | 911185 | 20049 | 1 | transfer_stalled | 1/3 | Нет | — |
| DarkElf | 17:55:40 | 20 | 983785 | 20049 | 2 | progress | 0/3 | Нет | — |
| DarkElf | 18:00:40 | 20 | 983785 | 20049 | 2 | transfer_stalled | 1/3 | Нет | — |
| DarkElf | 18:02:59 | 21 | 1056385 | 20049 | 3 | progress | 0/3 | Нет | — |
| Orc | 17:54:09 | 9 | 31700 | 30570 | 0 | no_progress | 1/3 | Нет | unconfirmed |
| Orc | 17:59:09 | 9 | 31700 | 30570 | 0 | no_progress | 2/3 | Нет | unconfirmed |
| Orc | 18:04:09 | 9 | 31700 | 30570 | 0 | no_progress | 3/3 | Да | — |
| Dwarf | 17:54:09 | 15 | 322361 | 20106 | 0 | no_progress | 1/3 | Нет | unconfirmed |
| Dwarf | 17:59:09 | 15 | 322361 | 20106 | 0 | no_progress | 2/3 | Нет | unconfirmed |
| Dwarf | 18:04:09 | 15 | 322361 | 20106 | 0 | no_progress | 3/3 | Да | — |

Классы, квесты, этапы и `accepted` за три окна не изменились. У всех `completed=0`, `proof=false`, `target_item=0`. Прочерк означает отсутствие поля в записи.

У DarkElf время событий смещено относительно общих границ окон из-за промежуточного прогресса. Приведены все фактические записи за выбранный период.

## Диагностика

| QA | Наблюдения за три окна |
|---|---|
| Human | Атаки 1 → 2 → 0. Цель вне видимости, последняя дистанция 9797. |
| Elf | Атаки 4 → 4 → 0. Цель вне видимости, дистанция 140385 → 129705 → 17376. |
| DarkElf | Два `transfer_stalled` с последующим восстановлением. Получено 145200 XP, собрано ещё 2 предмета. |
| Orc | Ошибки маршрута 3 → 5 → 6, `field_no_approach`. Наставник 30570, навык 29. Атак нет. |
| Dwarf | `state=closing`, цель видима, дистанция 852 → 684 → 845. Атак нет. |

**Итог:** четыре QA остановились на третьей попытке. DarkElf продолжил прохождение и к 18:14:10 UTC в том же процессе достиг 21-го уровня, 1202122 XP и пяти собранных предметов.

Источник — только существующие журналы. Процессы не объединялись.

## Сверка с исходниками

- В [world_qa_hunt.go на исследованном SHA](https://github.com/Traliaa/l2solo-go/blob/2d233dab7fc4283ca39bec5bf0d6bc74bda1238b/internal/interlude/world_qa_hunt.go#L180-L195) для Human и Elf достаточно активного квеста при proof=false, чтобы reselectHunt вернул protected. Это объясняет отсутствие смены зоны этим методом. Причина потери цели требует отдельной проверки. Для Orc и Dwarf проверь условия confirmed, маршрут и сближение отдельно.
- Архив владельца L2-Living-Worlds-0.1.27-patch.zip. Корень данных в ZIP — `L2-Living-Worlds-0.1.27-patch/L2J_Mobius_CT_0_Interlude github/dist/game/data/`.
- От корня — [Java №402, строка 403](scripts/quests/Q00402_PathOfTheHumanKnight/Q00402_PathOfTheHumanKnight.java#L403). В активном квесте с меткой 1168 за зачтённое убийство 20775 дают 1 единицу 1169 до 10. У [Java 485ebb43](https://github.com/Teravibes/L2-Living-Worlds/blob/485ebb43d461f51b68bc9f929073df6ea6988442/L2J_Mobius_CT_0_Interlude%20github/dist/game/data/scripts/quests/Q00402_PathOfTheHumanKnight/Q00402_PathOfTheHumanKnight.java#L398-L424) эта же логика, но есть дополнительная ветка диалога SIR_COLLIN_WINDAWOOD, отсутствующая в патче.
- XML ниже сверены с патчем. Открыть [XML по ID](README.md#spawns). Количество записей в XML не показывает число живых или доступных целей.

| last_npc | Относительно spawns/ | Записей |
|---|---|---:|
| 20775 | Others/19_21.xml, строки 96–115 | 20 |
| 20045 | Others/18_21.xml | 45 |
| 20049 | Others/19_20.xml | 22 |
| 30570 | OrcTerritory/OrcVillageNPCs.xml | 1 |
| 20106 | TalkingIsland/TalkingIslandMonsters.xml | 7 |
