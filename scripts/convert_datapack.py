"""Build a private JSON datapack using the existing importer for the active file set."""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
import zipfile

PREFIX = '/dist/game/data/'


def parse(raw):
    if re.search(br'<!\s*(DOCTYPE|ENTITY)', raw, re.I):
        raise ValueError('unsupported XML declaration')
    return ET.fromstring(raw, parser=ET.XMLParser(target=ET.TreeBuilder(insert_comments=True)))


def convert(node):
    out = {'comment': True} if node.tag is ET.Comment else {'tag': node.tag}
    if node.attrib:
        out['attrs'] = node.attrib
    if node.text is not None:
        out['text'] = node.text
    if node.tail is not None:
        out['tail'] = node.tail
    if len(node):
        out['children'] = [convert(child) for child in node]
    return out


def restore(obj):
    node = ET.Comment('') if obj.get('comment') else ET.Element(obj['tag'], obj.get('attrs', {}))
    node.text, node.tail = obj.get('text'), obj.get('tail')
    node.extend(restore(child) for child in obj.get('children', []))
    return node


class Definitions:
    def __init__(self, root):
        self.root = Path(root)
        raw = (self.root/'definitions.json').read_bytes()
        if hashlib.sha256(raw).hexdigest() != '2d0c0383f4ac945c3532a7814186828b140925ca30ce2af7ced9c42628b675bf':
            raise ValueError('unknown CT0 JSON manifest')
        self.files = json.loads(raw)['files']

    def verified_bytes(self, name):
        entry = self.files[name]
        raw = (self.root/('data' if entry['active'] else 'extra')/(name+'.json')).read_bytes()
        if hashlib.sha256(raw).hexdigest() != entry['sha256']:
            raise ValueError(f'corrupt definition: {name}')
        return raw

    def read(self, name, original=None, comments=False):
        if original is not None and hashlib.sha256(original).hexdigest() != self.files[name]['source']:
            raise ValueError(f'wrong archive for {name}')
        raw = self.verified_bytes(name)
        root = restore(json.loads(raw))
        if not comments:
            for parent in root.iter():
                for index in reversed(range(len(parent))):
                    child = parent[index]
                    if child.tag is ET.Comment:
                        if child.tail:
                            if index:
                                prev = parent[index-1]
                                prev.tail = (prev.tail or '') + child.tail
                            else:
                                parent.text = (parent.text or '') + child.tail
                        del parent[index]
        return root


def build(archive, target):
    target = target.absolute()
    if target.exists() or target.is_symlink():
        raise FileExistsError(target)
    with tempfile.TemporaryDirectory(dir=target.parent) as tmp, zipfile.ZipFile(archive) as source:
        root = Path(tmp)/'pack'
        subprocess.run([sys.executable, str(Path(__file__).with_name('import-ct0.py')), str(archive), str(root)], check=True)
        files = {}
        total = 0
        for entry in source.infolist():
            name = ('/'+entry.filename).partition(PREFIX)[2]
            if not name.lower().endswith('.xml'):
                continue
            path = PurePosixPath(name)
            total += entry.file_size
            if (path.is_absolute() or '..' in path.parts or '\\' in name or ':' in name
                    or entry.file_size > 16 << 20 or total > 128 << 20 or name in files):
                raise ValueError(f'unsafe or duplicate entry: {name}')
            raw = source.read(entry)
            node = parse(raw)
            data = json.dumps(convert(node), ensure_ascii=False, separators=(',', ':')).encode()
            if ET.tostring(restore(json.loads(data))) != ET.tostring(node):
                raise ValueError(f'round trip failed: {name}')
            xml = root/'data'/path
            active = xml.is_file()
            if active:
                if raw != xml.read_bytes():
                    raise ValueError(f'import mismatch: {name}')
                xml.unlink()
                # These trees are imported for legacy XML packs. The shared
                # JSON v1 manifest already verifies these under extra/.
                if name in ('stats/players/skillTrees/1stClass/HumanKnight.xml',
                            'stats/players/skillTrees/2ndClass/Paladin.xml',
                            'multisell/306893001.xml', 'multisell/306893002.xml', 'multisell/306893003.xml',
                            'Routes.xml', 'Doors.xml', 'zones/custom_script.xml', 'zones/effect.xml',
                            'scripts/ai/areas/ImperialTomb/FourSepulchers/FourSepulchers.xml'):
                    active = False
            dest = root/('data' if active else 'extra')/(name+'.json')
            dest.parent.mkdir(parents=True, exist_ok=True)
            with dest.open('xb') as f:
                f.write(data)
            files[name] = dict(active=active, sha256=hashlib.sha256(data).hexdigest(),
                               source=hashlib.sha256(raw).hexdigest())
        if len(files) != 1754 or any((root/'data').rglob('*.xml')):
            raise ValueError('incomplete Living Worlds 0.1.27 pack')
        manifest = dict(version='ct0-0.1.27/definitions-v1', files=files)
        (root/'definitions.json').write_text(json.dumps(manifest, sort_keys=True), encoding='utf-8')
        Definitions(root)  # Reject any unreviewed archive before publishing the directory.
        root.rename(target)
        print(target, len(files), 'verified definitions,', sum(f['active'] for f in files.values()), 'active files')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('target', type=Path)
    args = parser.parse_args()
    build(args.archive, args.target)
