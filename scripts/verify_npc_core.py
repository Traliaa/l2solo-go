"""Cross-check only static NPC core fields against the private CT0 XML."""
import json
from pathlib import Path
import sys
import xml.etree.ElementTree as ET


def check_attrs(node, values):
    for key, text in node.attrib.items():
        value = values[key]
        if isinstance(value, bool):
            expected = {'true': True, 'false': False}[text]
        else:
            expected = text if isinstance(value, str) else float(text)
        if expected != value:
            raise ValueError(f'{node.tag} {key} mismatch')


def verify(root, path):
    doc = json.loads(path.read_bytes())
    rows = doc['npcs']
    if doc['version'] != 'ct0-0.1.27/npc-core-v1' or len(rows) != 6519:
        raise ValueError('incomplete snapshot')
    if [r['id'] for r in rows] != sorted({r['id'] for r in rows}):
        raise ValueError('invalid ID order')
    index = {r['id']: r for r in rows}
    for file in (root/'data/stats/npcs').glob('*.xml'):
        for node in ET.parse(file).getroot().findall('npc'):
            row = index.pop(int(node.get('id')))
            check_attrs(node, row)
            for key in ('race', 'sex'):
                if node.findtext(key) != row[key]:
                    raise ValueError(f'{key} mismatch')
            for key in ('ai', 'stats', 'collision/radius', 'collision/height',
                        'stats/vitals', 'stats/attack', 'stats/defence',
                        'stats/speed/walk', 'stats/speed/run'):
                values = row
                for part in key.split('/'):
                    if part not in ('collision', 'speed'):
                        values = values[part]
                for child in node.findall(key):
                    check_attrs(child, values)
    if index:
        raise ValueError('unmatched NPCs')
    print(len(rows), 'NPC definitions verified')


if __name__ == '__main__':
    verify(Path(sys.argv[1]), Path(sys.argv[2]))
