"""Resolve CT0 icon links in a private Observer bank and report uncovered records."""
import argparse
import base64
import csv
import hashlib
import json
from pathlib import Path
import re
import xml.etree.ElementTree as ET
from zipfile import ZipFile

PREFIX = '/dist/game/data/'
PNG = b'\x89PNG\r\n\x1a\n'


def key(name):
    return name.strip().lower().removeprefix('icon.')


def skill_icons(skill):
    ref = skill.findtext('icon', '').strip()
    if ref.startswith('#'):
        table = next((t for t in skill.findall('table') if t.get('name') == ref), None)
        levels = (table.text or '').split() if table is not None else []
        return [key(level) for level in levels]
    return [key(ref)] if ref else []


# cleidsonh/l2-icones-nome at 44dccb6, private media only.
PACK_SHA256 = '666468bbec3e8ddd4f46b86ee79ec9167b468e7e8a0cf07874b891c1fc8447c9'


def pack_ref(kind, code, icon):
    if kind == 'items':
        if 9162 <= int(code) <= 9176 and icon and not icon.startswith('etc_'):
            return 'etc_' + icon
        if not icon:
            # The neighbouring Hot Spring letters and the corresponding CT0
            # herb skills (2246, 2247, 2280, 2281) supply the texture names.
            return {'8044': 'etc_alphabet_j_i00', '8156': 'etc_herb_red_i00',
                    '8157': 'etc_herb_blue_i00', '8606': 'etc_herb_red_i00',
                    '8607': 'etc_herb_blue_i00'}.get(code, '')
    if kind == 'skills' and code == '2239' and icon == 'ect_piece_of_paper_white_i00':
        return 'etc_piece_of_paper_white_i00'
    return '' if icon == 'skill0000' else icon


def supplement(pack, bank, records):
    # Attach by catalog ID only. Adding global texture aliases could shadow
    # a previously resolved item that shares the same XML texture.
    ids, names, images = bank['ids'], bank['names'], bank['images']
    textures = dict(names)
    matched = {}
    with pack.open('rb') as data:
        digest = hashlib.sha256()
        for block in iter(lambda: data.read(1 << 20), b''):
            digest.update(block)
        if digest.hexdigest() != PACK_SHA256:
            raise ValueError('unexpected icon archive version')
        with ZipFile(data) as archive:
            files = {}
            for entry in archive.infolist():
                path = entry.filename.partition('/')[2]
                if re.fullmatch(r'Icon/Texture/[\w.-]+\.png', path) or path == 'BranchIcon/Texture/etc_alphabet_j_i00.png':
                    files[key(Path(path).stem)] = entry
            for kind, code, _, icon, _ in records:
                lookup = 'skill'+code if kind == 'skills' else code
                if lookup in ids or (kind == 'items' and icon in names):
                    continue
                ref = pack_ref(kind, code, icon)
                if not ref or ref not in files:
                    continue
                if ref not in textures:
                    raw = archive.read(files[ref])
                    if not raw.startswith(PNG) or len(raw) > 256 << 10:
                        raise ValueError(ref)
                    textures[ref] = len(images)
                    images.append(base64.b64encode(raw).decode())
                ids[lookup] = textures[ref]
                matched[lookup] = ref
    return matched


def skill_art(bank, levels, sources, item_refs, resources):
    # Keep previews separate from native IDs. Multiple items are safe only
    # when every linked item resolves to the same image.
    names, ids, images = bank['names'], bank['ids'], bank['images']
    previews = {}
    for code, refs in levels.items():
        if 'skill'+code in ids:
            continue
        for level, ref in enumerate(refs, 1):
            if not ref or ref == 'skill0000':
                continue
            if ref not in names and ref in resources:
                names[ref] = len(images)
                images.append(base64.b64encode(resources[ref]).decode())
            if ref in names:
                previews[code] = dict(index=names[ref], level=level)
                break
        if code in previews or code not in sources:
            continue
        indexes = {names.get(ref, ids.get(item)) for item in sources[code] for ref in item_refs[item]}
        if len(indexes) == 1 and None not in indexes:
            previews[code] = dict(index=indexes.pop(), items=sorted(sources[code], key=int))
    bank['skillArt'] = previews


def resolve(archive, bank, client=None, pack=None):
    names, ids, images = bank['names'], bank['ids'], bank['images']
    previous_names, previous_ids = names.copy(), ids.copy()
    for code, idx in ids.items():
        if re.fullmatch('skill[0-9]+', code):
            names.setdefault(f'skill{int(code[5:]):04}', idx)
    resources = {}
    records = []
    used = {}
    levels, sources, item_refs = {}, {}, {}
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
                if kind == 'skills':
                    levels[code] = skill_icons(node)
                    icon = levels[code][0] if levels[code] else ''
                else:
                    icon = key(next((x.get('val', '') for x in node.findall('set')
                                     if x.get('name') == 'icon'), ''))
                    item_refs.setdefault(code, set()).add(icon)
                    for link in node.iter('skill'):
                        target = link.get('skillId') or link.get('id')
                        if target:
                            sources.setdefault(target, set()).add(code)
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
    if pack:
        matched = supplement(pack, bank, records)
        for i, row in enumerate(report):
            lookup = ('skill' if row[0] == 'Навык' else '') + row[1]
            ref = matched.get(lookup, '')
            report[i] = (*row[:-1], 'Найдено' if ref else row[-1], ref)
    skill_art(bank, levels, sources, item_refs, resources)
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('bank', type=Path, help='fresh icons.json from observer_art.py')
    parser.add_argument('report', type=Path, help='private CSV outside the media directory')
    parser.add_argument('--client-icons', type=Path, help='optional directory with exported PNG textures')
    parser.add_argument('--icon-pack', type=Path, help='optional pinned l2-icones-nome ZIP')
    args = parser.parse_args()
    bank = json.loads(args.bank.read_text())
    with ZipFile(args.archive) as source:
        report = resolve(source, bank, args.client_icons, args.icon_pack)
    with args.report.open('w', encoding='utf-8-sig', newline='') as f:
        writer = csv.writer(f, delimiter=';')
        columns = ['Раздел', 'ID', 'Название CT0', 'Иконка XML', 'Файл CT0', 'Ссылки на навык', 'Результат']
        if args.icon_pack:
            columns.append('Связь из дополнительного пакета')
        writer.writerow(columns + ['Иллюстрация в Observer'])
        for row in report:
            art = bank['skillArt'].get(row[1]) if row[0] == 'Навык' else None
            note = ''
            if art:
                note = ('Уровень ' + str(art['level']) if 'level' in art else
                        'Предметы ' + ', '.join(art['items']))
            writer.writerow((*row, note))
    tmp = args.bank.with_suffix('.json.tmp')
    tmp.write_text(json.dumps(bank))
    tmp.replace(args.bank)
    for kind in ('Навык', 'Предмет'):
        rows = [r for r in report if r[0] == kind]
        print(kind, len(rows), 'checked,', sum(r[6] == 'Найдено' for r in rows), 'resolved')
