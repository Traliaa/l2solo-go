"""Independently compare the generated standard item snapshot with Living Worlds XML."""
from pathlib import Path
import json
import sys
import xml.etree.ElementTree as ET


def condition(node):
    if (node.text or '').strip():
        raise ValueError('unexpected condition text')
    out = {'tag': {'Space': '', 'Local': node.tag}}
    if node.attrib:
        out['attrs'] = [{'Name': {'Space': '', 'Local': k}, 'Value': v} for k, v in node.items()]
    if len(node):
        out['children'] = [condition(child) for child in node]
    return out


def item(node):
    row = dict(node.attrib)
    row['id'] = int(row['id'])
    for child in node:
        if child.tag == 'conditions':
            row.setdefault('conditions', []).append(condition(child))
        elif child.tag == 'set' and set(child.attrib) == {'name', 'val'}:
            row.setdefault('sets', []).append({'key': child.get('name'), 'value': child.get('val')})
        elif child.tag == 'skills' and not child.attrib:
            for skill in child:
                if skill.tag != 'skill':
                    raise ValueError(skill.tag)
                data = dict(skill.attrib)
                for key in ('id', 'level'):
                    data[key] = int(data[key])
                if 'type_chance' in data:
                    data['chance'] = data.pop('type_chance')
                row.setdefault('skills', []).append(data)
        elif child.tag == 'stats' and not child.attrib:
            for stat in child:
                if stat.tag != 'stat' or set(stat.attrib) != {'type'}:
                    raise ValueError(stat.tag)
                row.setdefault('stats', []).append({'key': stat.get('type'), 'value': stat.text})
        else:
            raise ValueError(child.tag)
    return row


def verify(root, path):
    items = [item(e) for f in (root/'data/stats/items').glob('*.xml') for e in ET.parse(f).getroot()]
    items.sort(key=lambda i: i['id'])
    actual = json.loads(path.read_bytes())['items']
    if len(items) != 9208 or len(actual) != len(items):
        raise ValueError('invalid count')
    for idx, (expected, got) in enumerate(zip(items, actual), 1):
        if expected['id'] != idx or expected != got:
            raise ValueError(f'item mismatch at {idx}')
    for key in ('items', 'sets', 'stats', 'skills', 'conditions'):
        print(key, len(items) if key == 'items' else sum(len(i.get(key, [])) for i in items))


if __name__ == '__main__':
    verify(Path(sys.argv[1]), Path(sys.argv[2]))
