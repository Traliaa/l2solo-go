"""Rebuild the CT0 route inventory from the bundled Java/XML, without a world."""
import argparse
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

DOC = Path(__file__).resolve().parent
sys.path.insert(0, str(DOC / "ct0-0.1.27"))
import reference

FIRST = [1, 4, 7, 11, 15, 19, 22, 26, 29, 32, 35, 39, 42, 45, 47, 50, 54, 56]
PROOF = [1145, 1161, 1190, 1292, 1201, 1204, 1217, 1230, 1235,
         1244, 1252, 1261, 1270, 1592, 1615, 1631, 1642, 1635]
SCENARIO = {11: 214, 19: 212, 32: 212, 45: 211, 56: 216}


def wanted(k):
    return re.search(r'/(PlayerClass|[A-Za-z]+Change[12]|Q00(?:4[01]\d|2[123]\d)_\w+)\.java$'
                     r'|/skillTrees/(StartingClass|1stClass|2ndClass)/\w+\.xml$', k)


def admission():
    """Only direct starter/class pairs. Never count subclass exceptions."""
    allowed = []
    for script in ('world_one_racial_paths.sql', 'world_one_second_paths.sql'):
        sql = (DOC.parent / 'scripts' / script).read_text(encoding='utf8')
        pairs = sql.split('(t.starter,c.class_id) IN (', 1)[1].split(' OR EXISTS', 1)[0]
        allowed.append({(int(a), int(b)) for a, b in re.findall(r'\((\d+),(\d+)\)', pairs)
                        if int(b) < 58})
    if not allowed[0] or allowed[0] != allowed[1]:
        raise ValueError('review ordinary views separately')
    go = (DOC.parent / 'internal/interlude/world_second.go').read_text(encoding='utf8')
    choices = go.split('var secondChoices = map[int32]int32{', 1)[1].split('}', 1)[0]
    return allowed[0], {int(i) for i in re.findall(r'(\d+):', choices)}


def build():
    allowed, planned = admission()
    files = {Path(k).name: b.decode() for k, b in reference.read_files(
        {k: (g, d) for k, g, d in reference.catalog() if wanted(k)})}
    classes = {}
    names = {}
    for name, num, parent in re.findall(
            r'^\s*(\w+)\((\d+), [^;\n]+Race\.\w+, (\w+)\)', files['PlayerClass.java'], re.M):
        i = int(num)
        if i <= 57:
            names[name] = i
            classes[i] = (name, names.get(parent, -1))
    trees = {}
    for key, src in files.items():
        if key.endswith('.xml'):
            tree = ET.fromstring(src).find('skillTree')
            i = int(tree.get('classId'))
            parent = classes[i][1]
            if parent >= 0:
                assert int(tree.get('parentClassId')) == parent, key
            trees[i] = (key[:-4], sum(int(s.get('getLevel', '0')) <= 40
                                      for s in tree.findall('skill')))
    assert set(classes) == set(trees) == set(range(58))
    trials = {int(i): tuple(map(int, (a, b, c))) for i, a, b, c in re.findall(
        r'^\| (\d+) [^|]+\|(\d+)\|(\d+)\|(\d+)\|',
        (DOC / 'ADVANCED_PROFESSIONS.md').read_text(encoding='utf8'), re.M)}
    assert len(trials) == 31
    proofs = dict(enumerate(PROOF, 401))
    evidence = []
    conditions = []
    masters = {}
    for q in [*range(401, 419), *range(211, 234)]:
        key, src = next((k, v) for k, v in files.items() if k.startswith(f'Q{q:05}_'))
        values = dict(re.findall(r'\bint\s+(\w+)\s*=\s*(\d+)\s*;', src))
        if q < 400:
            proofs[q] = int(next(v for k, v in values.items() if k.startswith('MARK_')))
        item = next(k for k, v in values.items() if v == str(proofs[q]))
        assert re.search(r'giveItems\(player, ' + item + r'\b', src), key

        def ids(method):
            args = re.findall(method + r'\((.*?)\);', src, re.S)
            tokens = [a.strip() for arg in args for a in arg.split(',')]
            return ', '.join(dict.fromkeys(values.get(a, a) for a in tokens)) or '—'

        checks = re.findall(r'getQuestItemsCount\(player, (\w+)\)\s*(==|!=|>=|<=|>|<)\s*(\d+)\b', src)
        tests = [f'{values.get(i, i)} {op} {n}' for i, op, n in checks]
        args = re.findall(r'(hasQuestItems|hasAtLeastOneQuestItem|takeItems|getQuestItemsCount)\(player, ([^)]+)\)', src)
        required = []
        for method, raw in args:
            fields = raw.split(',') if method.startswith('has') else [raw.split(',')[0]]
            for field in fields:
                name = field.strip()
                required.append(values.get(name, name))
        items = ', '.join(dict.fromkeys(required)) or '—'
        predicates = ', '.join(dict.fromkeys(tests)) or '—'
        conditions.append(f'|{q}|{ids("addTalkId")}|{items}|{predicates}|')

        handins = []
        for m in re.finditer(r'giveItems\(player, ' + item + r'\b', src):
            branch = src[:m.start()]
            case = re.findall(r'case ([^:]+):', branch)[-1]
            if case.startswith('"'):
                block = re.search(r'(?:case "\d{5}-[^"]+":\s*)+\{[^{}]*$', branch)
                assert block, key
                handins.extend(re.findall(r'case "(\d{5})-', block[0]))
            else:
                handins.append(values['KAIEN'] if q == 222 else values[case])
        finish = ', '.join(dict.fromkeys(handins))
        evidence.append(f'|{q}|{key[:-5]}|{ids("addStartNpc")}|{ids("addKillId")}|{finish}|{proofs[q]}|')
    test = (DOC.parent / "internal/interlude/world_knight_transfer_test.go").read_text(encoding="utf-8")
    cases = re.search(r'func TestOrdinaryTransferCT0\([^}]+?range \[\]int32\{([0-9, ]+)\}', test)
    transfers = {int(i) for i in cases[1].split(',')}
    extra = (DOC.parent / "internal/interlude/world_additional_transfer_test.go").read_text(encoding="utf-8")
    scripted = {int(i) for i in re.findall(r'(?m)^\s*\{(4\d\d), ', extra.split("func (tc extraPath)")[0])}
    if transfers & scripted or transfers | scripted != set(range(401, 419)):
        raise ValueError("check CT0 first-transfer scenario inventory")
    rows = []
    for second, qs in sorted(trials.items()):
        first = classes[second][1]
        base = classes[first][1]
        q = 401 + FIRST.index(first)

        def master(rank, quests):
            for name, src in files.items():
                if not name.endswith(f'Change{rank}.java'):
                    continue
                if all(re.search(fr'\b{proofs[x]}\b', src) for x in quests):
                    code = name[:-5]
                    npcs = re.search(r'int\[\] NPCS\s*=\s*\{([^}]+)', src)[1]
                    masters[code] = ', '.join(re.findall(r'\b3\d{4}\b', npcs))
                    return code
            raise ValueError(quests)

        def label(i):
            return f'{i} {trees[i][0]}'

        flags = [(base, first) in allowed, first in planned, (base, second) in allowed]
        gates = ' / '.join('да' if flag else 'нет' for flag in flags)
        status = 'не проверено'
        if first in planned:
            status = 'есть план первой, вторую сверить'
        if first in SCENARIO:
            status = f'сценарий до {first}, стоп Q{SCENARIO[first]} до смены'
        if q in transfers:
            status = 'I — стенд PostgreSQL, II — нет' + (' · ' + status if first in SCENARIO else '')
        if q in scripted:
            status = 'I — дополнительный сценарий, II — нет'
        start_check = 'packet' if base in (25, 38, 49) else 'packet + ordinary + pulse'
        marks = '/'.join(str(proofs[x]) for x in qs)
        stages = '/'.join(map(str, qs))
        skills = '/'.join(str(trees[i][1]) for i in (base, first, second))
        m1, m2 = master(1, [q]), master(2, qs)
        rows.append(f'|{label(base)}|{start_check}|Q{q} → {proofs[q]} → {label(first)}|{stages}|'
                    f'{marks} → {label(second)}|{m1} / {m2}|{skills}|{gates}|{status}|')

    if len(allowed) != 26 or len(planned) != 9:
        raise ValueError('update coverage counts')
    return '\n'.join(rows), '\n'.join(evidence), '\n'.join(conditions), '\n'.join(
        f'|{k}|{v}|' for k, v in sorted(masters.items()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    rows, evidence, conditions, masters = build()
    output = DOC / 'CT0_BOT_ROUTES.md'
    result = f"""# Interlude 0.1.27 · маршруты обычных ботов

Проверка допуска по исходникам текущей ветки. Пересборка из корня проекта через
`python3 docs/ct0_routes.py`, сверка без записи с флагом `--check`.
Источник иерархии — PlayerClass.java и skillTrees. Для 31 цели использованы тройки из
[таблицы испытаний](ADVANCED_PROFESSIONS.md). Скрипт проверяет родителя по XML,
выдачу каждого знака через giveItems и наличие набора ID в файле смены класса.
Проверка констант не доказывает правильность каждой ветви Java или Go.

## Контрольные точки

- 1–19. Только исходная экипировка и добыча. Фиксировать NPC, добычу, расходы и повторный вход. Серверный [тест урока](../internal/interlude/tutorial_memo_test.go) охватывает девять классов через packet с заданным уроном через land. В ordinary для 0, 10, 18, 31, 44, 53 проверяются выбор наставника, бой через coursePulse и tick, подбор, обмен, сдача письма и повторный вход. У 25, 38, 49 нет слота в world_one_population.sql. Гремлин и наставник заданы в области видимости, поверхность плоская, броски фиксированы. В pulse те же шесть стартовых классов достигли уровня 2 с 87 XP и 56 SP после повторного входа. Автономный путь до 19 не подтверждён.
- 19–20. Взять первый квест, исполнить условия, сдать, получить знак. У подходящего мастера с уровня 20 проверить расход знака и класс после повторного входа.
- 20–39. Обучение за накопленные SP, фактическое оружие, броня и расходники. Начинать испытания с 35, 37, 39 при выполнении условий Java. Возврат после смерти и после разрыва проверять до и после выдачи знаков.
- 39–40+. Сдать испытания. Для перехода нужны три знака, подходящий родитель, уровень от 40 и разрешённый мастер. Проверить списания, сохранение класса, навыки и следующий бой без повторных наград.

Для **каждой строки** обычное прохождение без помощи, фактические покупки, навыки,
экипировка, возобновление после смерти и разрыва на всех этапах и клиент остаются
неподтверждёнными. Нет полного свидетельства ни для одной из 31 целей.
Числа дерева показывают количество записей skill до 40 включительно для трёх классов,
включая автообучение. Это не число выученных навыков.

В [TestOrdinaryTransferCT0](../internal/interlude/world_knight_transfer_test.go)
на [073a131](https://github.com/Traliaa/l2solo-go/actions/runs/53082639324)
прошли девять первых профессий из 18, все девять доступных обычной популяции.
В таблице пометка «I — стенд PostgreSQL» означает наличие сценария для первой
профессии. Он общий для всех её специализаций. Пометка «II — нет» означает,
что этот сценарий заканчивается до второй профессии. Опыт до 20 получен
в упрощённых боях. NPC размещены в зоне видимости. В последующей проверке
для 20775, 27024 и 20359 используются атаки через party.pulse и противники
с 3 HP, для остальных целей сохранены сценарные события убийства. Проверены диалог, обмен знака, класс и повторный вход.

Ещё девять первых профессий проверяются отдельно через
[TestAdditionalTransferCT0](qa-ai-paths-route.md). Их строки помечены
«дополнительный сценарий». Покрытие первой смены на стенде составляет 18/18,
из них 9/18 доступны обычному планировщику при текущем допуске SQL.

[TEST_TRIO_FIVE](BOT_CLIENT_CHECKS.md) использовал ускоренную шкалу XP и условного учителя.
Номер остановки описывает первую профессию из этого опыта, не отдельную попытку
каждой специализации. У 4, 11, 15 имеется также [сценарная проверка](PROGRESS.md)
TEST_TRIO_CAREER. Для 44 [навигация](../internal/interlude/world_profession_orc_route_test.go)
до 30570 не доказывает принятие Q414. [Пять QA](LEVEL50_AUDIT_20261231.md) учитываются отдельно.
Для w1_starter проверены статические ограничения двух представлений из
[world_one_racial_paths.sql](../scripts/world_one_racial_paths.sql) и
[world_one_second_paths.sql](../scripts/world_one_second_paths.sql).
SQL I и SQL II показывают наличие пары стартового и текущего класса без сабкласса
(9 из 18 и 17 из 31). Go II означает допуск родителя в secondChoices.
Это необходимые условия, а не наблюдение установленной БД или повторного входа.
Допуск secondChoices покрывает
родителей 4, 11, 15, 19, 22, 32, 35, 45, 56. Конкретный выбор зависит от конфигурации,
доступных шаблонов, уже принятых испытаний и номера бота.

|Старт|Q999, тест|19–20 квест → знак → класс|35/37/39|40+ знаки → класс|Скрипты мастеров|Деревья|SQL I / Go II / SQL II|Свидетельство или пробел|
|---|---|---|---|---|---|---|---|---|
{rows}

## Квесты

Цели взяты из addKillId. Список включает альтернативы и условные цели.
Количество, источник материалов, очередность и выбор NPC сдачи зависят от ветви.
Для каждого ID проверять исходный onTalk, onEvent и onKill командой
`python3 docs/ct0-0.1.27/reference.py quest ID`. Прочерк означает отсутствие прямой регистрации.

|ID|Java|Старт|Цели убийств|Сдача|Знак|
|---|---|---|---|---|---|
{evidence}

## Промежуточные диалоги и предметы

NPC перечислены по addTalkId. В третьем столбце собраны аргументы hasQuestItems,
hasAtLeastOneQuestItem, getQuestItemsCount и takeItems. В последнем показаны
прямые сравнения количества с числом. В Q402 предел в 10 ожерелий ограничивает
выпадение. Для 1171 порог 10 управляет звуком, а 12 — добычей и сдачей. Расход при сдаче проверяется отдельно. Альтернативы и повторы
объединены. Выражения с переменными и массивами нужно раскрывать на конкретной
ветви. Проверки через суммы, экипировку и локальные переменные в последнем
столбце не отражены.

|ID|NPC разговора|Проверка или списание|Условия количества|
|---|---|---|---|
{conditions}

## Зарегистрированные мастера

Это NPCS из village_master. Доступность конкретного NPC на карте и видимость
пункта диалога дополнительно проверяются на сервере.

|Скрипт|NPC|
|---|---|
{masters}
"""
    if parser.parse_args().check:
        if result != output.read_text(encoding="utf8"):
            raise SystemExit("CT0 route inventory differs")
    else:
        output.write_bytes(result.encode())


if __name__ == "__main__":
    main()
