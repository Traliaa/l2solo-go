# Стартовый Wind Strike у обычных ботов

База проверки `445a9ae`. Тест `TestWorldBotWindStrike` использует `loadRoster`, `applyBonuses` и `loadSkills` с файлами CT0 0.1.27. В `StartingClass` у Human Mystic (10), Elven Mystic (25) и Dark Mystic (38) стоит `autoGet="true"` для навыка 1177 ранга 1. В стартовом дереве Orc Mystic (49) этого навыка нет. Это проверка классов по XML, без вывода об их долях в генераторе мира.

В `01100-01199.xml` базовое время применения Wind Strike I составляет 4000 мс, перезарядка 6000 мс, дальность 600. На старте маг тратит 2 MP, затем ещё 7 MP. Игровой обработчик учитывает скорость магии.

## Результат

Прошли все 12 сочетаний трёх классов, двух значений `L2SOLO_BARTZ_COMBAT` (0 и 1) и двух стартовых запасов MP (полный или 8). В проверенных ситуациях зависаний не обнаружено. Рабочий код не менялся.

Обычный бот первого уровня без `qaPilot` выбирал цель второго уровня на расстоянии 32, пропуская более близкую цель третьего уровня. При полном запасе он сначала применял Wind Strike, при 8 MP начинал сближение без списания MP и без запуска перезарядки. В обоих случаях бот доходил до дистанции ближнего боя и повторял физический удар по готовности.

| Класс | MP после боя с первым заклинанием | MP после боя со стартом на 8 MP | MP после восстановления | MP в начале нового каста |
|---|---:|---:|---:|---:|
| 10 | 51 | 9 | 59 | 57 |
| 25 | 51 | 9 | 59 | 57 |
| 38 | 50 | 9 | 58 | 56 |

Проверка проходит через `huntingParty.pulse` на ровной тестовой карте. После начала второго физического удара тест задаёт состояние погибшего монстра с долгим возрождением. Восстановление происходит по обычным тактам с интервалом 3 секунды. Следующий противник появляется после полного восстановления, и бот снова начинает Wind Strike. Проверка не измеряет получение награды за убийство, опыт и сквозное прохождение уровней.

## Воспроизведение

Для запуска из корня проекта после сборки web достаточно 27 файлов из локальных архивов `skills.tar.xz` и `stats.tar.xz`. Пример PowerShell использует отдельный пустой временный каталог.

```powershell
$env:TEST_TRIO_PACK = Join-Path $env:TEMP ("wind-" + [guid]::NewGuid().ToString() + "/dist/game")
@'
from pathlib import Path
import os, sys
sys.path.insert(0, "docs/ct0-0.1.27")
import reference as r
dest = Path(os.environ["TEST_TRIO_PACK"]).parents[1]
trees = {k:(g,d) for k,g,d in r.catalog() if "/StartingClass/" in k and k.endswith(".xml")}
batches = set()
for k,b in r.read_files(trees,dest):
    if "/skillTrees/" in k:
        for node in r.ET.fromstring(b).iter("skill"):
            lo = int(node.get("skillId"))//100*100
            batches.add(f"dist/game/data/stats/skills/{lo:05}-{lo+99:05}.xml")
batches.add("dist/game/data/stats/statBonus.xml")
list(r.read_files({k:(g,d) for k,g,d in r.catalog() if k in batches}, dest))
'@ | python -B -
go test ./internal/interlude -run '^TestWorldBotWindStrike$' -count=1 -v
```

Без `TEST_TRIO_PACK` тест пропускается. Для проверки нужно увидеть `PASS` каждого из 12 подслучаев в локальном выводе.
