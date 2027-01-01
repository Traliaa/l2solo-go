# Обычные боты Interlude. Проверка маршрутов 1–40+

Срез по ef242e4. Учитываются обычные w1_starter_ в мире 1 при наличии соответствующих представлений, шаблонов классов и квестов. Ни один результат ниже не доказывает непрерывный проход с первого уровня. Для зачёта нужен журнал одного и того же бота с исходной позиции до обеих смен профессии, включая бой, расход ресурсов, доказательства квестов и повторный вход. Настройки мира не менялись.

| Стартовый класс | Первая профессия по ID | Вторая по ID с extended_paths | Ограничение обычного ИИ |
|---|---|---|---|
| Human Fighter 0 | 4 Knight | 5, 6 | Нет выбора 1 Warrior и 7 Rogue |
| Human Mystic 10 | 11 Wizard, 15 Cleric | 11 → 12, 13, 14 • 15 → 16, 17 | Ветка 15 требует поддержки расширенных путей |
| Elven Fighter 18 | 19 Elven Knight, 22 Elven Scout | 19 → 20, 21 • 22 → 23, 24 | Ветка 22 требует поддержки расширенных путей |
| Elven Mystic 25 | — | — | Распределитель не создаёт старт 25, нет выбора 26, 29 |
| Dark Fighter 31 | 32 Palus Knight, 35 Assassin | 32 → 33, 34 • 35 → 36, 37 | Ветка 35 требует поддержки расширенных путей |
| Dark Mystic 38 | — | — | Нет старта 38 и выбора 39, 42 |
| Orc Fighter 44 | 45 Orc Raider | 46 | Нет выбора 47 Monk |
| Orc Mystic 49 | — | — | Нет старта 49 и выбора 50 |
| Dwarven Fighter 53 | 56 Artisan | 57 | Нет выбора 54 Scavenger основным классом |

Доступны 6 из 9 стартов, 9 из 18 первых профессий и 17 из 31 вторых на уровне выбора целей. В таблице не учтены подклассы, третьи профессии и отдельные QA-пилоты. Для обычной популяции нужны scripts/world_one_population.sql и соответствующий вариант world_one_population_ready. Выбор альтернативы первой профессии зависит от career_version, расширенной второй — от extended_paths. Сверены world_course.go, world_racial.go, world_second.go, profession/promotion.go и scripts/world_one_second_paths.sql. Установка представлений в этот прогон не входит.

## Подтверждение

- TestBotSpecializations проверяет выбор специализации на слотах 4–78, связь с родительским классом и сохранение выбора при наличии принятого испытания или знака. Это проверка выбора, без выдачи награды игровым сервером.
- TestRacialObjectives проверяет шаги шести путей Q406, Q407, Q410, Q411, Q414 и Q418 на тестовых состояниях. Сами переходы между населёнными пунктами требуют отдельной приёмки.
- TestOrdinaryProfessionCourseRouting, TestOrdinaryProfessionNPCApproach, TestOrdinaryProfessionGateFallback и TestOrdinaryOrcRouteScopeAndDeadline проверяют маршрутизацию на тестовой геометрии.

## Сверка с XML CT0 0.1.27

Повторить из docs/ct0-0.1.27 через python3 -B, передав блок на стандартный ввод. Модуль reference проверяет хеши архива и файлов. Значение берётся из classId, а не из имени файла.

```python
import reference as r
from pathlib import Path
import xml.etree.ElementTree as ET
groups = ("StartingClass", "1stClass", "2ndClass")
files = {k:(g,d) for k,g,d in r.catalog() if k.startswith("dist/game/data/stats/players/templates/") and k.endswith(".xml") and k.split("/")[-2] in groups}
found = {k:{} for k in groups}
for name, raw in r.read_files(files):
    stage = name.split("/")[-2]
    i = int(ET.fromstring(raw).findtext("classId"))
    assert i not in found[stage]
    found[stage][i] = Path(name).stem
for k in groups:
    print(k, len(found[k]), sorted(found[k].items()))
assert [len(found[k]) for k in groups] == [9,18,31]
assert [found["StartingClass"][i] for i in (25,38,49)] == ["ElvenMystic","DarkMystic","OrcMystic"]
```

Эталон содержит 58 различных шаблонов этих трёх ступеней. ElvenMystic (25), DarkMystic (38), OrcMystic (49) присутствуют в XML. SQL-распределитель ordinary выбирает только 0, 10, 18, 31, 44, 53. Для трёх отсутствующих стартов нет записей firstPaths, alternatives и выбора первой профессии в careerStep. Наличие правил сервера и шаблонов не запускает бота по этим маршрутам. При расширенном выборе обычный бот не получает следующие ветви.

| Первая профессия | Вторая профессия |
|---|---|
| 1 Warrior | 2 Gladiator, 3 Warlord |
| 7 Rogue | 8 TreasureHunter, 9 HawkEye |
| 26 ElvenWizard | 27 Spellsinger, 28 ElementalSummoner |
| 29 ElvenOracle | 30 ElvenElder |
| 39 DarkWizard | 40 Spellhowler, 41 PhantomSummoner |
| 42 ShillienOracle | 43 ShillienElder |
| 47 OrcMonk | 48 Tyrant |
| 50 OrcShaman | 51 Overlord, 52 Warcryer |
| 54 Scavenger | 55 BountyHunter |

Первичный прогон на ef242e4 дал шесть PASS для перечисленных проверок выбора и навигации. TestWorldPartyProfessionSources пропущен без полного TEST_TRIO_PACK. Архив XML не содержит геоданных для непрерывного маршрута. Ручная смена класса и принудительное добавление стартов в действующий пул не выполнялись.

## Отдельные результаты стартового обучения

| Классы | Q999 через команды | Q999 через обычный цикл ИИ | Обе профессии от первого уровня |
|---|---|---|---|
| 0, 10, 18, 31, 44, 53 | 6/6 | 6/6 | Нет подтверждений |
| 25, 38, 49 | 3/3 | Нет в стандартной генерации | Нет подтверждений |

Проверено на объединении 1d61527 с исправлениями восстановления. Использованы изолированная база, данные CT0 и тестовая геометрия. Обработчики выбора персонажа и EnterWorld выполнены внутри процесса. Запуск клиента и сетевое соединение не проверялись.

## Выход из обучения на второй уровень

В TestTutorialMemoCT0/pulse с bb1b931 все шесть классов обычного пула (0, 10, 18, 31, 44, 53) после трёх боёв дошли до уровня 2 с 87 XP и 56 SP, завершённым Q999 и повторным EnterWorld. По отдельной диагностике до и после входа у бойцов по 397 зарядов 5789, у мага 200 зарядов 5790. Условия боя и карта тестовые. Уровни 19, 20 и 40 в этом сценарии не достигнуты.

## Первая профессия на отдельной PostgreSQL 17

| Квест | Класс | Переход через наставника и повторный вход | Самостоятельный маршрут с первого уровня |
|---|---|---|---|
| Q402 | 0 → 4 Knight | Пройден | Не подтверждён |
| Q404 | 10 → 11 Wizard | Пройден | Не подтверждён |
| Q407 | 18 → 22 Elven Scout | Пройден | Не подтверждён |
| Q411 | 31 → 35 Assassin | Пройден | Не подтверждён |
| Q414 | 44 → 45 Orc Raider | Пройден | Не подтверждён |

Проверено 5 из 18 первых профессий в TestOrdinaryTransferCT0. До уровня 20 выбран упрощённый противник с 1 HP, после чего NPC находятся рядом и события квестовых убийств воспроизводятся через обработчики. Прямой записи XP, знака или класса нет. Проверка не доказывает автономную прокачку или завершение второй профессии.
