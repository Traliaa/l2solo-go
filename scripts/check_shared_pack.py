"""Run standard Go services on loopback with two disposable PostgreSQL databases."""
import argparse
from contextlib import contextmanager, ExitStack
import hashlib
from decimal import Decimal, ROUND_HALF_UP
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess as sp
import tempfile
import time
import xml.etree.ElementTree as ET
from zipfile import ZipFile

from convert_datapack import Definitions


def run(*cmd, **kwargs):
    return sp.run(cmd, check=True, timeout=180, **kwargs)


def require(ok, detail):
    if not ok:
        raise RuntimeError(detail)


@contextmanager
def service(binary, name, env, ready):
    with tempfile.TemporaryFile() as logs:
        proc = sp.Popen([binary, name], env=env, stdout=logs, stderr=sp.STDOUT)
        try:
            for _ in range(300):
                if proc.poll() is not None:
                    break
                if ready():
                    yield
                    return
                time.sleep(.1)
            logs.seek(0)
            raise RuntimeError(logs.read().decode())
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(12)
                except sp.TimeoutExpired:
                    proc.kill()
                    proc.wait()


def rejected(binary, name, env, message):
    with tempfile.TemporaryFile() as logs:
        proc = sp.run([binary, name], env=env, timeout=25, stdout=logs, stderr=sp.STDOUT)
        logs.seek(0)
        output = logs.read().decode()
        require(proc.returncode != 0 and message in output, output)


def verify_release(pack, source):
    definitions = Definitions(pack).files.copy()
    with ZipFile(source) as archive:
        for entry in archive.infolist():
            path = ('/'+entry.filename).partition('/dist/game/data/')[2]
            if not path.endswith('.xml'):
                continue
            require(entry.file_size <= 16 << 20, path)
            expected = definitions.pop(path)['source']
            require(hashlib.sha256(archive.read(entry)).hexdigest() == expected, path)
    require(not definitions, 'incomplete release archive')


def test(tmp, args):
    binary = tmp/'solo'
    run('go', 'build', '-trimpath', '-o', binary, './cmd/l2solo')
    pack = tmp/'pack'
    shutil.copytree(args.pack, pack)
    require(not any(pack.rglob('*.xml')), 'mixed pack')
    sock = tmp/'observer.sock'
    with socket.socket() as probe:
        probe.bind(('127.0.0.1', 7781))
        port = probe.getsockname()[1]
    addr = ('127.0.0.1', port)
    env = dict(PATH=os.environ['PATH'], CT0_DATAPACK=str(pack), CT0_REQUIRE_JSON='1',
               CT0_OBSERVER_SOCKET=str(sock), LOGIN_LISTEN='127.0.0.1:0',
               GAME_LISTEN=f'127.0.0.1:{port}')
    if args.items:
        shutil.copyfile(args.items, pack/'items.json')
    env['CT0_ITEMS_JSON'] = str(pack/'items.json')
    require((pack/'items.json').is_file(), 'include items.json or pass --items')
    host = f'host={tmp} user=postgres sslmode=disable'
    psql = ['psql', '-XqAt', '-v', 'ON_ERROR_STOP=1']
    run(*psql, host+' dbname=postgres', input=b'CREATE ROLE l2solo_web LOGIN; CREATE DATABASE packed; CREATE DATABASE legacy;')

    def request(endpoint):
        return json.loads(run('curl', '-fsS', '--max-time', '8', '--unix-socket', sock,
                              'http://observer/world/api/'+endpoint, stdout=sp.PIPE).stdout)

    def check_card(kind, code, source):
        node = ET.parse(args.xml/'data'/source).find(f"./*[@id='{code}']")
        require(node is not None, source)
        card = request(f'catalog?kind={kind}&page=1&q={code}')['items'][0]
        require((card['code'], card['source'], card['tag'], card['name']) ==
                (code, source, node.get('type'), node.get('name')), code)
        props = card['props']
        if kind == 'items':
            sets = {x.get('name'): x.get('val') for x in node.findall('set')}
            for key in ('weapon_type', 'etcitem_type', 'bodypart', 'crystal_type', 'is_stackable', 'icon'):
                require(props.get(key) == sets.get(key), (code, key))
            stats = {x.get('type'): x.text for x in node.findall('stats/stat')}
            require(card.get('stats') == stats, (code, 'stats'))
        else:
            require(props.get('equipment', []) == [x.attrib for x in node.findall('equipment')], code)
            for key in ('drop', 'spoil'):
                require(props[key] == [x.attrib for x in node.findall(f'.//{key}//item')], (code, key))
                expected = []
                for i, group in enumerate(node.findall(f'dropLists/{key}/group'), 1):
                    items = group.findall('item')
                    java, cumulative, remaining = {}, Decimal(0), Decimal(100)
                    if key == 'drop' and len(items) > 1:
                        for item in sorted(items, key=lambda x: Decimal(x.get('chance'))):
                            cumulative += Decimal(item.get('chance'))
                            selected = remaining * min(Decimal(1), cumulative * Decimal(group.get('chance')) / 10000)
                            java[item] = selected.quantize(Decimal('1e-12'), rounding=ROUND_HALF_UP)
                            remaining -= selected
                    for item in items:
                        chance = Decimal(item.get('chance'))
                        odds = dict(group=i, groupChance=group.get('chance'))
                        threshold = chance * Decimal(group.get('chance')) / 100
                        odds['baseChance'] = format(min(Decimal(100), threshold).normalize(), 'f')
                        if item in java:
                            odds['javaChance'] = format(java[item].normalize(), 'f')
                        expected.append(odds)
                for item in node.findall(f'dropLists/{key}/item'):
                    expected.append(dict(baseChance=format(min(Decimal(100), Decimal(item.get('chance'))).normalize(), 'f')))
                require(card.get('loot', {}).get(key, []) == expected, (code, key, 'odds'))

    def listening():
        with socket.socket() as probe:
            return probe.connect_ex(addr) == 0

    def observe():
        with socket.socket() as probe:
            # Match Go's listener when the previous run still has TIME_WAIT sockets.
            probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            probe.bind(('127.0.0.1', 18090))
            probe.listen(1)
        with ExitStack() as stack:
            stack.enter_context(service(binary, 'login-server', env, listening))
            stack.enter_context(service(binary, 'observer', web, sock.exists))
            meta = request('meta')
            frame = request('snapshot')
            cells = frame['cells']
            mobs = sum(c['alive'] + c['dead'] for c in cells)
            actors = sum(c['npcs'] for c in cells) + mobs
            weapons = request('catalog?kind=items&page=1&category=weapons&grade=S')['total']
            counts = actors, mobs, frame['regions'], weapons
            print(name, counts, meta, flush=True)
            require(counts == (2123, 562, 158, 68), counts)
            require(len(request('actors')['actors']) == actors, 'live actors')
            require(request('heroes') == [], 'unexpected heroes in empty database')
            for code in ('14', '17'):
                check_card('items', code, 'stats/items/00000-00099.xml')
            check_card('npcs', '20003', 'stats/npcs/20000-20099.xml')
            for code in ('29019', '29066', '29067', '29068'):
                check_card('raids', code, 'stats/npcs/29000-29099.xml')
            skills = request('catalog?kind=skills&page=1')
            require(skills['total'] == 2598 and all(x['role'] not in ('service', 'unconfirmed') for x in skills['items']), 'visible skills')
            roles = {'player': '426', 'effect': '5104', 'unconfirmed': '1404', 'item': '2062', 'npc': '4217', 'pet': '4717', 'service': '7029'}
            total = 0
            for role, code in roles.items():
                url = 'catalog?kind=skills&category='+role+'&page='
                first = request(url+'1')
                if role == 'npc':
                    from observer_npc_skills import is_npc_skill
                    pages = [first] + [request(url+str(i)) for i in range(2, (first['total']+29)//30+1)]
                    rows = [row for page in pages for row in page['items']]
                    require(len({x['code'] for x in rows}) == first['total'] == 1097, 'NPC skill count')
                    require(all(is_npc_skill(int(x['code'])) and x['name'].strip() and x['role'] == role
                                for x in rows), 'NPC skill names and roles')
                if role == 'player':
                    require(first['total'] == 673, 'player skill count')
                if role in ('effect', 'unconfirmed'):
                    ids = ({5104, 5105, *range(5123, 5130), 5134, 5145} if role == 'effect' else
                           {165, 332, 333, 444, *range(1316, 1320), 1373, 1404, *range(5130, 5134)})
                    require(first['total'] == len(ids) and {int(x['code']) for x in first['items']} == ids, role)
                    for skill in ids:
                        visible = request('catalog?kind=skills&page=1&q='+str(skill))['items']
                        require(any(x['code'] == str(skill) for x in visible) == (role == 'effect'), skill)
                last = request(url+str((first['total']+29)//30))
                total += first['total']
                require(len(last['items']) == (first['total']-1)%30+1, ('last page', role))
                require(all(x['role'] == role for x in first['items']+last['items']), role)
                require(request(url+'1&q='+code)['items'][0]['code'] == code, (role, code))
            require(total == request('catalog?kind=skills&page=1&category=all')['total'] == 2700, 'all skills')
            for code in ('392', '1377', '2100', '4468', '7029'):
                require(not any(x['code'] == code for x in request('catalog?kind=skills&page=1&q='+code)['items']), code)
                require(request('catalog?kind=skills&page=1&category=service&q='+code)['items'][0]['code'] == code, code)
            for code, query in [('4217', 'mass%20teleport'), ('4235', 'gustav')]:
                rows = request('catalog?kind=skills&page=1&category=npc&q='+query)['items']
                require(any(row['code'] == code and row['name'] for row in rows), ('script name', code))
            for code in ('392', '1377', '2062'):
                row = request('catalog?kind=skills&page=1&category=all&q='+code)['items'][0]
                require(row['code'] == code and row['name'] == '', ('unnamed skill', code))
            require(request('catalog?kind=skills&page=1&q=00300-00399')['total'] == 0, 'filename leaked')
            return counts, meta

    # XML and the release ZIP are independent test oracles only.
    verify_release(pack, args.archive)
    expected = dict(classes=89, doors=547, exchange=8704, experience=81, items=9215,
                    npcs=6316, other=37248, raids=225, recipes=871, regions=42, shops=19202,
                    skills=2700, spawns=23264, teleports=1407, training=13997, zones=2533)
    offline = dict(env)
    offline.pop('CT0_ITEMS_JSON')
    with service(binary, 'observer', offline, sock.exists):
        require(request('meta') == expected, 'catalog differs from release')
        check_card('npcs', '20003', 'stats/npcs/20000-20099.xml')
        status = run('curl', '-sS', '--unix-socket', sock, '-o', os.devnull, '-w', '%{http_code}',
                     'http://observer/world/api/heroes', stdout=sp.PIPE).stdout
        require(status == b'503', 'heroes must require a database')
    rejected(binary, 'observer', dict(env, CT0_DATAPACK=str(args.xml), CT0_REQUIRE_JSON=''),
             'requires definitions.json')
    rejected(binary, 'observer', dict(env, CT0_ITEMS_JSON=str(pack/'definitions.json')),
             'invalid Interlude item snapshot checksum')
    for name in ('packed', 'legacy'):
        dsn = host+' dbname='+name
        web = dict(env, DATABASE_URL=dsn.replace('user=postgres', 'user=l2solo_web'))
        env['DATABASE_URL'] = dsn
        if name == 'legacy':
            # Only the game has an XML rollback path.
            env.pop('CT0_REQUIRE_JSON')
            env['CT0_DATAPACK'] = str(args.xml)
        run(binary, 'migrate', env=env)
        run(*psql, dsn, '-c', f"INSERT INTO game_servers VALUES (1,'Test','127.0.0.1',{port},true)")
        for _ in range(2):
            run(*psql, dsn, '-f', 'scripts/observer_state.sql')
        if name == 'legacy':
            run(*psql, dsn, '-c', """CREATE TABLE world_observer.catalog(id int);
                CREATE TABLE world_observer.source(id int);
                CREATE VIEW world_observer.definition_hashes AS SELECT id FROM world_observer.source""")
            for _ in range(2):
                run(*psql, dsn, '-f', 'scripts/observer_retire_catalog.sql')
        require(run(*psql, dsn, '-c', "SELECT table_name FROM information_schema.tables "
                    "WHERE table_schema='world_observer'", stdout=sp.PIPE).stdout == b'heroes\n', 'unexpected static SQL')
        if name == 'packed':
            baseline = observe()
            require(baseline[1] == expected, 'catalog differs with database')
            run(*psql, dsn, '-c', """INSERT INTO player_accounts(username,password_hash) VALUES ('tester','unused');
                INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp)
                VALUES ('tester',0,'Tester',0,0,0,0,0,68)""")
            with service(binary, 'observer', web, sock.exists):
                hero, = request('heroes?q=TEST')
                require(hero['profession'] == 'HumanFighter' and hero['level'] == 2, hero)
                run(*psql, dsn, '-c', 'UPDATE interlude_characters SET xp=363')
                require(request('heroes')[0]['level'] == 3, 'stale hero')
            bad = next((pack/'extra').rglob('*.xml.json'))
            original = bad.read_bytes()
            bad.write_bytes(original+b' ')
            for cmd, config in [('observer', web), ('login-server', env)]:
                rejected(binary, cmd, config, 'CT0 checksum mismatch')
            bad.write_bytes(original)
        else:
            require(observe() == baseline, 'game rollback catalog or snapshot differs')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ('pack', 'xml', 'archive'):
        parser.add_argument(arg, type=Path)
    parser.add_argument('--items', type=Path, help='include the verified standard item snapshot')
    inputs = parser.parse_args()
    with tempfile.TemporaryDirectory(dir='/tmp') as root:
        pg = Path(root)/'pg'
        run('initdb', '-D', pg, '-A', 'trust', '-U', 'postgres', '-E', 'UTF8', '--locale=C', stdout=sp.DEVNULL)
        run('pg_ctl', '-D', pg, '-l', root+'/pg.log', '-o', "-k "+root+" -h ''", '-w', 'start')
        try:
            test(Path(root), inputs)
        finally:
            run('pg_ctl', '-D', pg, '-w', 'stop')
