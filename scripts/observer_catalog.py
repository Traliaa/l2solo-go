"""Build a PostgreSQL snapshot from a verified JSON pack or Living Worlds ZIP. Pipe to psql -X -v ON_ERROR_STOP=1."""
import argparse
import hashlib
import json
from pathlib import PurePosixPath
import re
import sys
import xml.etree.ElementTree as ET
from zipfile import ZipFile

PREFIX = '/dist/game/data/'
SECTIONS = {'stats/items': 'items', 'stats/npcs': 'npcs', 'stats/skills': 'skills',
            'Recipes.xml': 'recipes', 'spawns': 'spawns', 'teleporters': 'teleports',
            'stats/players/templates': 'classes', 'stats/players/skillTrees': 'training',
            'buylists': 'shops', 'multisell': 'exchange', 'zones': 'zones', 'mapregion': 'regions',
            'stats/players/experience.xml': 'experience', 'Doors.xml': 'doors'}


def records(path, root):
    kind = next((v for k, v in SECTIONS.items() if path == k or path.startswith(k + '/')), 'other')
    nodes = root
    if kind == 'classes':
        nodes = [root]
    elif kind == 'spawns':
        nodes = root.iter('npc')
    elif kind == 'teleports':
        nodes = root.iter('location')
    elif kind == 'training':
        nodes = root.iter('skill')
    for seq, e in enumerate(nodes, 1):
        a = e.attrib
        ident = a.get('id') or a.get('skillId') or e.findtext('classId') or a.get('level') or ''
        name = a.get('name') or a.get('skillName') or a.get('town') or PurePosixPath(path).stem
        tag = a.get('type') or a.get('kind') or e.tag
        if kind == 'npcs' and tag in ('RaidBoss', 'GrandBoss'):
            kind_row = 'raids'
        else:
            kind_row = kind
        props = dict(a)
        for child in e:
            if child.tag == 'set' and 'name' in child.attrib:
                props[child.get('name')] = child.get('val', '')
            elif len(child) == 0 and child.text and child.text.strip():
                props[child.tag] = child.text.strip()
            elif child.attrib and isinstance(props.get(child.tag, []), list):
                props.setdefault(child.tag, []).append(child.attrib)
        if kind in ('npcs', 'raids'):
            for key in ('drop', 'spoil'):
                props[key] = [dict(x.attrib) for x in e.findall('.//'+key+'//item')]
        yield [path, seq, kind_row, ident, name, tag, json.dumps(props, ensure_ascii=False, separators=(',', ':'))]


def emit(row):
    print('\t'.join(str(v).replace('\\', '\\\\').replace('\t', '\\t').replace('\n', '\\n').replace('\r', '\\r') for v in row))


def export(archive, definitions=None):
    paths = {}
    total = 0
    digest = hashlib.sha256()
    if archive is None:
        paths = dict.fromkeys(definitions.files)
    for entry in archive.infolist() if archive else ():
        _, sep, path = ('/'+entry.filename).partition(PREFIX)
        if not sep or not path.lower().endswith('.xml'):
            continue
        total += entry.file_size
        if total > 128 << 20 or entry.file_size > 16 << 20 or path in paths or '..' in path.split('/') or path.startswith('/'):
            raise ValueError('invalid source file or data volume')
        paths[path] = entry
    if not {'Recipes.xml', 'stats/players/experience.xml'}.issubset(paths):
        raise ValueError('missing Living Worlds data')
    print("""BEGIN;
SET LOCAL lock_timeout='4s';
SET LOCAL statement_timeout='5min';
SET LOCAL search_path=pg_catalog;
SELECT pg_advisory_xact_lock(10681772);
CREATE SCHEMA IF NOT EXISTS world_observer;
REVOKE ALL ON SCHEMA world_observer FROM PUBLIC;
CREATE TABLE IF NOT EXISTS world_observer.source(path text PRIMARY KEY, digest text NOT NULL, payload bytea NOT NULL);
CREATE TABLE IF NOT EXISTS world_observer.catalog(path text NOT NULL, seq integer NOT NULL, kind text NOT NULL,
 code text NOT NULL, name text NOT NULL, tag text NOT NULL, props jsonb NOT NULL, PRIMARY KEY(path,seq));
CREATE INDEX IF NOT EXISTS catalog_lookup ON world_observer.catalog(kind,code);
CREATE TEMP TABLE incoming (LIKE world_observer.source INCLUDING INDEXES) ON COMMIT DROP;
CREATE TEMP TABLE parsed (LIKE world_observer.catalog INCLUDING INDEXES) ON COMMIT DROP;
COPY pg_temp.incoming FROM STDIN;""")
    for path, entry in sorted(paths.items()):
        raw = archive.read(entry) if archive else definitions.verified_bytes(path)
        if archive is None:
            total += len(raw)
        if archive and re.search(br'<!\s*(DOCTYPE|ENTITY)', raw, re.I):
            raise ValueError('unexpected XML declaration in '+path)
        checksum = hashlib.sha256(raw).hexdigest()
        digest.update((path+'\0'+checksum).encode())
        emit((path, checksum, '\\x'+raw.hex()))
    print('\\.\nCOPY pg_temp.parsed FROM STDIN;')
    counts = {}
    for path, entry in sorted(paths.items()):
        raw = archive.read(entry) if archive else None
        root = definitions.read(path, raw) if definitions else ET.fromstring(raw)
        for row in records(path, root):
            counts[row[2]] = counts.get(row[2], 0)+1
            emit(row)
    if not set(SECTIONS.values()).issubset(counts):
        raise ValueError('incomplete catalog')
    print("""\\.
DO $guard$ BEGIN
 IF EXISTS(SELECT 1 FROM world_observer.source old LEFT JOIN pg_temp.incoming i USING(path)
           WHERE old.digest IS DISTINCT FROM i.digest)
 THEN RAISE EXCEPTION 'Existing source differs. Stage a new version separately.'; END IF;
END $guard$;
INSERT INTO world_observer.source SELECT * FROM pg_temp.incoming ON CONFLICT DO NOTHING;
INSERT INTO world_observer.catalog SELECT * FROM pg_temp.parsed ON CONFLICT DO NOTHING;
""".rstrip())
    if archive is None:
        print("""CREATE OR REPLACE VIEW world_observer.definition_hashes AS
 SELECT path, digest, encode(sha256(payload),'hex') AS actual FROM world_observer.source;
GRANT SELECT ON world_observer.definition_hashes TO l2solo_web;
""".rstrip())
    print("""CREATE OR REPLACE VIEW world_observer.heroes AS
 SELECT c.object_id,c.name,c.class_id,c.xp,c.sp,
 (SELECT count(*) FROM public.interlude_training t WHERE t.character_id=c.object_id) AS skills,
 (SELECT count(*) FROM public.interlude_items i WHERE i.character_id=c.object_id AND i.equipped_slot>=0) AS equipped
 FROM public.interlude_characters c;
GRANT SELECT ON world_observer.heroes TO l2solo_web;
GRANT USAGE ON SCHEMA world_observer TO l2solo_web;
GRANT SELECT ON world_observer.catalog TO l2solo_web;
ANALYZE world_observer.catalog;
COMMIT;""")
    print(len(paths), total, digest.hexdigest(), counts, file=sys.stderr)


if __name__ == '__main__':
    from convert_datapack import Definitions
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--definitions', help='verified JSON pack, omit ZIP for a JSON-only source index')
    parser.add_argument('archive', nargs='?')
    args = parser.parse_args()
    definitions = Definitions(args.definitions) if args.definitions else None
    if args.archive:
        with ZipFile(args.archive) as source:
            export(source, definitions)
    elif definitions:
        export(None, definitions)
    else:
        parser.error('specify --definitions or a ZIP archive')
