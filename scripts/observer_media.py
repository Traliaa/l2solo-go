"""Build private map, skill illustrations and item references from an operator's CT0 archive."""
import argparse
import collections
from decimal import Decimal, ROUND_HALF_UP
import json
import re
import struct
import xml.etree.ElementTree as ET
from pathlib import Path
from zipfile import ZipFile

from observer_npc_skills import is_npc_skill, npc_index, npc_summary


def java_group_odds(group):
    """ZIP 0.1.27 at x1, before the level check and NPC-wide cap."""
    items = group.findall('item')
    if len(items) < 2:
        return {}
    reach, running, result = Decimal(1), Decimal(0), {}
    for row in sorted(items, key=lambda x: Decimal(x.attrib['chance'])):
        running += Decimal(row.attrib['chance'])
        roll = min(Decimal(100), running * Decimal(group.attrib['chance']) / 100)
        result[row] = (reach * roll).quantize(Decimal('1e-12'), rounding=ROUND_HALF_UP)
        reach *= 1 - roll / 100
    return result


# Observer summaries for CT0 records without a base description.
SUMMARIES = {
    1035: ('Increases resistance to hold, sleep and mental attacks.',
           'Повышает сопротивление удержанию, сну и ментальным атакам.'),
    2099: ('Returns you to town after a five-minute cast where escape is allowed.',
           'Возвращает в город после пяти минут подготовки, если в зоне разрешён выход.'),
    5124: ('Attempts to remove song and dance effects within a radius of 200.',
           'Пытается снять эффекты песен и танцев в радиусе 200.'),
    5130: ('Deals fire magic damage with power 300.', 'Наносит магический урон огнём. Мощность 300.'),
    5131: ('Deals water magic damage with power 300.', 'Наносит магический урон водой. Мощность 300.'),
    5132: ('Deals wind magic damage with power 300.', 'Наносит магический урон ветром. Мощность 300.'),
    5133: ('Deals dark magic damage with power 300.', 'Наносит магический урон тьмой. Мощность 300.'),
    5134: ('Attempts to dismiss summons within a radius of 200.',
           'Пытается отозвать призванных существ в радиусе 200.'),
    5144: ('Triggered by Mirage to make the attacker lose their target.',
           'Срабатывает от «Миража» и пытается сбить цель атакующего.'),
    49900: ('Mounts the Gold Wyvern.', 'Позволяет оседлать золотую виверну.'),
    49991: ('Mounts the Twilight Dragon.', 'Позволяет оседлать сумеречного дракона.'),
    49992: ('Mounts the Wind Dragon.', 'Позволяет оседлать дракона ветра.'),
    100000: ('Increases movement speed and evasion for 30 seconds.',
             'На 30 секунд повышает скорость передвижения и уклонение.'),
}


def skill_text(skill):
    comments = [(x.text or '').strip() for x in skill if x.tag is ET.Comment]
    ranks = [v for v in comments if v.startswith('Level ') and '(+' not in v and len(v) < 800]
    if ranks:
        return ranks[:100]
    # Only a leading description is prose. Inline comments label elements,
    # costs and magic types. Enchantment notes are not base descriptions.
    if len(skill) and skill[0].tag is ET.Comment:
        text = comments[0]
        if 16 <= len(text) < 800 and not text.startswith('Level '):
            return [text]
    return []


def training_index(classes, trees):
    by_skill = collections.defaultdict(list)
    parents = {}
    for tree in trees:
        kind = tree.attrib['type']
        code = tree.get('classId')
        if kind == 'classSkillTree':
            if code not in classes or code in parents:
                raise ValueError(f'unknown or duplicate class {code}')
            parents[code] = tree.get('parentClassId')
        groups = collections.defaultdict(list)
        for row in tree.findall('skill'):
            rank, level = int(row.attrib['skillLevel']), int(row.attrib['getLevel'])
            if rank < 1 or level < 1:
                raise ValueError('invalid skill rank or training level')
            groups[row.attrib['skillId']].append([rank, level, row.get('autoGet') == 'true'])
        for skill, ranks in groups.items():
            by_skill[skill].append(dict(kind=kind, classId=code, ranks=sorted(ranks)))
    for code in parents:
        seen = set()
        while code is not None:
            if code in seen or code not in parents:
                raise ValueError('invalid skill tree ancestry')
            seen.add(code)
            code = parents[code]
    return dict(classes=classes, parents=parents, skills=by_skill)


def build(archive, dest, definitions=None):
    dest.mkdir(exist_ok=False)
    sources = collections.defaultdict(list)
    stats, towns, icons = {}, [], []
    classes, trees, summaries = {}, [], {}
    npcs, skills = [], {}
    total = 0
    for entry in archive.infolist():
        path = ('/'+entry.filename).partition('/dist/game/data/')[2]
        if not path or entry.is_dir() or not path.endswith(('.xml', '.png')):
            continue
        if entry.file_size > 16 << 20:
            raise ValueError(path)
        if path == 'world map.png':
            raw = archive.read(entry)
            if raw[:8] != b'\x89PNG\r\n\x1a\n' or struct.unpack('>II', raw[16:24]) != (1812, 2620):
                raise ValueError('unsupported projection')
            (dest/'atlas.png').write_bytes(raw)
        elif re.fullmatch(r'skill icons/Texture/skill[0-9]{4,6}\.png', path):
            code = int(Path(path).stem[5:])
            raw = archive.read(entry)
            if not raw.startswith(b'\x89PNG\r\n\x1a\n'):
                continue
            (dest/f'skill{code}.png').write_bytes(raw)
            icons.append(code)
        elif re.fullmatch(r'(stats/items/[^/]+|stats/npcs/(custom/)?[^/]+|stats/skills/(custom/)?[^/]+|stats/players/(classList|skillTrees/.+)|mapregion/[^/]*town[^/]*)\.xml', path):
            total += entry.file_size
            raw = archive.read(entry)
            if total > 128 << 20 or re.search(br'<!\s*(DOCTYPE|ENTITY)', raw, re.I):
                raise ValueError(path)
            root = definitions.read(path, raw, comments=True) if definitions else ET.fromstring(raw, parser=ET.XMLParser(target=ET.TreeBuilder(insert_comments=True)))
            if path == 'stats/players/classList.xml':
                classes = {x.attrib['classId']: x.attrib['name'] for x in root.findall('class')}
                continue
            if path.startswith('stats/players/skillTrees/'):
                trees.extend(root.findall('skillTree'))
                continue
            for skill in root.findall('skill'):
                code = int(skill.get('id'))
                skills[code] = skill
                text = skill_text(skill)
                if not text and code in SUMMARIES:
                    english, summaries[code] = SUMMARIES[code]
                    text = [english]
                if not text and is_npc_skill(code):
                    english, summaries[code] = npc_summary(skill)
                    text = [english]
                (dest/f'skill{code}.json').write_text(json.dumps(text))
            if path.startswith('mapregion/'):
                town = root.find('region')
                points = town.findall('respawnPoint')
                if points and town.get('name') != 'floran_town':
                    towns.append(dict(name=town.get('town'), **{
                        axis.lower(): round(sum(int(p.get(axis)) for p in points)/len(points))
                        for axis in 'XY'}))
            for item in root.findall('item'):
                stats[int(item.get('id'))] = {s.get('type'): s.text for s in item.findall('stats/stat')}
            if path.startswith('stats/npcs/'):
                npcs.extend(root.findall('npc'))
            for n in root.findall('npc'):
                for kind in ('drop', 'spoil'):
                    for table in n.findall('dropLists/'+kind):
                        for group in [table, *table.findall('group')]:
                            java = java_group_odds(group) if kind == 'drop' and group is not table else {}
                            for row in group.findall('item'):
                                chance = Decimal(row.attrib['chance'])
                                if group is not table:
                                    chance = chance * Decimal(group.attrib['chance']) / 100
                                source = dict(
                                    id=int(n.get('id')), name=n.get('name'), level=int(n.get('level','0')),
                                    raid=n.get('type') in ('RaidBoss','GrandBoss'), kind=kind,
                                    chance=float(min(chance, 100)), low=int(row.get('min')), high=int(row.get('max')))
                                if row in java:
                                    source['javaChance'] = float(java[row])
                                if chance > 100:
                                    source['rollThreshold'] = float(chance)
                                sources[int(row.get('id'))].append(source)
    if not (dest/'atlas.png').exists() or not towns or not sources or not stats:
        raise ValueError('incomplete media')
    training = training_index(classes, trees)
    training['summaries'] = summaries
    training['npc'] = npc_index(npcs, skills)
    training['npc']['effects'] = {code: [e.attrib['name'] for e in skill.iter('effect')]
                                  for code, skill in skills.items() if is_npc_skill(code)}
    if len(training['parents']) != 89:
        raise ValueError('incomplete CT0 class trees')
    (dest/'training.json').write_text(json.dumps(training, separators=(',', ':')))
    for code, values in stats.items():
        loot = sorted(sources.get(code, []), key=lambda x: -x['chance'])
        (dest/f'item{code}.json').write_text(json.dumps(dict(stats=values, sources=loot), allow_nan=False))
    (dest/'places.json').write_text(json.dumps(dict(towns=towns, icons=icons)))
    print(len(towns), 'towns', len(icons), 'icons', len(stats), 'items')


if __name__ == '__main__':
    from convert_datapack import Definitions
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--definitions', help='verified JSON pack matching the private archive')
    parser.add_argument('archive')
    parser.add_argument('dest', type=Path)
    args = parser.parse_args()
    with ZipFile(args.archive) as source:
        build(source, args.dest, Definitions(args.definitions) if args.definitions else None)
