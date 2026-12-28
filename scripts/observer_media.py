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


def build(archive, dest, definitions=None):
    dest.mkdir(exist_ok=False)
    sources = collections.defaultdict(list)
    stats, towns, icons = {}, [], []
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
        elif re.fullmatch(r'(stats/(items|npcs|skills)/[^/]+|mapregion/[^/]*town[^/]*)\.xml', path):
            total += entry.file_size
            raw = archive.read(entry)
            if total > 128 << 20 or re.search(br'<!\s*(DOCTYPE|ENTITY)', raw, re.I):
                raise ValueError(path)
            root = definitions.read(path, raw, comments=True) if definitions else ET.fromstring(raw, parser=ET.XMLParser(target=ET.TreeBuilder(insert_comments=True)))
            for skill in root.findall('skill'):
                descriptions = []
                for child in skill:
                    if child.tag is ET.Comment:
                        text = (child.text or '').strip()
                        if text.startswith('Level ') and len(text) < 800 and '(+' not in text:
                            descriptions.append(text)
                code = int(skill.get('id'))
                (dest/f'skill{code}.json').write_text(json.dumps(descriptions[:100]))
            if path.startswith('mapregion/'):
                town = root.find('region')
                points = town.findall('respawnPoint')
                if points and town.get('name') != 'floran_town':
                    towns.append(dict(name=town.get('town'), **{
                        axis.lower(): round(sum(int(p.get(axis)) for p in points)/len(points))
                        for axis in 'XY'}))
            for item in root.findall('item'):
                stats[int(item.get('id'))] = {s.get('type'): s.text for s in item.findall('stats/stat')}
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
