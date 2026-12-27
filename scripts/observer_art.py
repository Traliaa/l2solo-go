"""Pack only World Observer artwork from an operator-supplied L2Solo tarball."""
import argparse
import base64
import json
from pathlib import Path
import re
import tarfile


def pack(src, dest):
    files = {}
    total = 0
    prefix = 'L2Solo/src/WorldObserver/public/'
    with tarfile.open(src, 'r:gz') as archive:
        for entry in archive:
            if not entry.isfile() or not entry.name.startswith(prefix):
                continue
            key = entry.name[len(prefix):]
            if key == 'map-tiles/overview.webp':
                (dest/'overview.json').write_text(json.dumps(base64.b64encode(archive.extractfile(entry).read()).decode()))
                continue
            if '._' in key or not re.fullmatch(r'world-observer-logo.png|map-tiles/\d\d_\d\d\.webp|item-icons/[\w./-]+\.(?:json|png|jpg)', key):
                continue
            total += entry.size
            if total > 48 << 20 or entry.size > 6 << 20 or key in files:
                raise ValueError('invalid asset pack')
            files[key] = archive.extractfile(entry).read()
    (dest/'logo.png').write_bytes(files['world-observer-logo.png'])
    tiles = {Path(key).stem: base64.b64encode(raw).decode() for key, raw in files.items() if key.startswith('map-tiles/')}
    (dest/'tiles.json').write_text(json.dumps(tiles))
    images, keys, ids = [], {}, {}
    for key, raw in files.items():
        if key.startswith('item-icons/') and key.endswith(('.jpg', '.png')):
            keys[key[11:].lower()] = len(images)
            images.append(base64.b64encode(raw).decode())
    for name in ('c4-client', 'index', 'supplemental'):
        for code, row in json.loads(files['item-icons/'+name+'.json'])['items'].items():
            if isinstance(row, str):
                path = row
            else:
                path = row.get('localFile') or 'icons/'+(row.get('iconFile') or '')
            if path.lower() in keys:
                ids[code] = keys[path.lower()]
    names = {Path(key).stem: idx for key, idx in keys.items()}
    for path in dest.glob('skill*.png'):
        ids[path.stem] = len(images)
        images.append(base64.b64encode(path.read_bytes()).decode())
    (dest/'icons.json').write_text(json.dumps(dict(images=images, names=names, ids=ids)))
    print(len(tiles), 'tiles', len(keys), 'art files', len(ids), 'links')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive')
    parser.add_argument('dest', type=Path)
    args = parser.parse_args()
    pack(args.archive, args.dest)
