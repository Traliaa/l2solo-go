"""Resolve CT0 icon links in a private Observer bank and report uncovered records."""
import argparse
import base64
import csv
import json
from pathlib import Path
import re
import xml.etree.ElementTree as ET
from zipfile import ZipFile

PREFIX = '/dist/game/data/'
PNG = b'\x89PNG\r\n\x1a\n'


def key(name):
    return name.strip().lower().removeprefix('icon.')


def skill_icon(skill):
    ref = skill.findtext('icon', '').strip()
    if ref.startswith('#'):
        table = next((t for t in skill.findall('table') if t.get('name') == ref), None)
        levels = (table.text or '').split() if table is not None else []
        ref = levels[0] if levels else ''
    return key(ref)


def resolve(archive, bank, client=None):
    names, ids, images = bank['names'], bank['ids'], bank['images']
    previous_names, previous_ids = names.copy(), ids.copy()
    for code, idx in ids.items():
        if re.fullmatch('skill[0-9]+', code):
            names.setdefault(f'skill{int(code[5:]):04}', idx)
    resources = {}
    records = []
    used = {}
    total = 0

    def add(name, raw):
        nonlocal total
        total += len(raw)
        if total > 48 << 20 or not raw.startswith(PNG) or len(raw) > 256 << 10:
            raise ValueError(f'invalid icon export: {name}')
        if name in resources and raw != resources[name]:
            raise ValueError(f'ambiguous texture: {name}')
        resources[name] = raw

    xml_bytes = 0
    for entry in archive.infolist():
        path = ('/'+entry.filename).partition(PREFIX)[2]
        if re.fullmatch(r'skill icons/Texture/[\w.-]+\.png', path):
            name = key(Path(path).stem)
            if name not in names:
                if entry.file_size > 256 << 10:
                    raise ValueError(path)
                add(name, archive.read(entry))
        if not re.fullmatch(r'stats/(skills|items|npcs|players/skillTrees)/.+\.xml', path):
            continue
        xml_bytes += entry.file_size
        if xml_bytes > 128 << 20 or entry.file_size > 16 << 20:
            raise ValueError(path)
        raw = archive.read(entry)
        if re.search(br'<!\s*(DOCTYPE|ENTITY)', raw, re.I):
            raise ValueError(path)
        root = ET.fromstring(raw)
        kind = path.split('/')[1]
        if kind in ('skills', 'items'):
            for node in root:
                code = node.attrib['id']
                icon = skill_icon(node) if kind == 'skills' else key(next(
                    (x.get('val', '') for x in node.findall('set') if x.get('name') == 'icon'), ''))
                records.append((kind, code, node.get('name', ''), icon, path))
        if kind in ('items', 'npcs', 'players'):
            for skill in root.iter('skill'):
                code = skill.get('skillId') or skill.get('id')
                used.setdefault(code, set()).add({'items':'предмет', 'npcs':'NPC', 'players':'обучение'}[kind])
    if client:
        if not client.is_dir():
            raise ValueError('client export directory not found')
        for path in sorted(client.rglob('*')):
            if path.suffix.lower() == '.png' and not path.is_symlink() and path.is_file():
                if path.stat().st_size > 256 << 10:
                    raise ValueError(path)
                add(key(path.stem), path.read_bytes())

    report = []
    for kind, code, name, icon, path in sorted(records, key=lambda x: (x[0], int(x[1]), x[4])):
        skill = kind == 'skills'
        lookup = 'skill'+code if skill else code
        before = previous_ids.get(lookup) if skill else previous_names.get(icon, previous_ids.get(lookup))
        candidates = [icon]
        if skill:
            candidates.append(f'skill{int(code):04}')
        for ref in candidates:
            if not ref or ref == 'skill0000':
                continue
            if ref in resources and ref not in names:
                names[ref] = len(images)
                images.append(base64.b64encode(resources[ref]).decode())
            if ref in names:
                if skill:
                    ids.setdefault(lookup, names[ref])
                break
        after = ids.get(lookup) if skill else names.get(icon, ids.get(lookup))
        if before is None or not name:
            report.append(('Навык' if skill else 'Предмет', code, name, icon, path,
                           ', '.join(sorted(used.get(code, ()))) if skill else '',
                           'Нет изображения' if after is None else 'Найдено'))
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('bank', type=Path, help='fresh icons.json from observer_art.py')
    parser.add_argument('report', type=Path, help='private CSV outside the media directory')
    parser.add_argument('--client-icons', type=Path, help='optional directory with exported PNG textures')
    args = parser.parse_args()
    bank = json.loads(args.bank.read_text())
    with ZipFile(args.archive) as source:
        report = resolve(source, bank, args.client_icons)
    with args.report.open('w', encoding='utf-8-sig', newline='') as f:
        writer = csv.writer(f, delimiter=';')
        writer.writerow(['Раздел', 'ID', 'Название CT0', 'Иконка XML', 'Файл CT0', 'Ссылки на навык', 'Результат'])
        writer.writerows(report)
    tmp = args.bank.with_suffix('.json.tmp')
    tmp.write_text(json.dumps(bank))
    tmp.replace(args.bank)
    for kind in ('Навык', 'Предмет'):
        rows = [r for r in report if r[0] == kind]
        print(kind, len(rows), 'checked,', sum(r[-1] == 'Найдено' for r in rows), 'resolved')
