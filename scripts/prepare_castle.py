"""Extract private CT0 Gludio geometry for the single-castle session controller."""
import json
import sys
import re
import zipfile
import xml.etree.ElementTree as ET
from pathlib import Path

with zipfile.ZipFile(sys.argv[1]) as archive:
    def data(name):
        path, = [p for p in archive.namelist() if p.endswith('/dist/game/data/'+name+'.xml')]
        return ET.fromstring(archive.read(path))

    def zones(name):
        return [dict(Min=int(z.get('minZ')), Max=int(z.get('maxZ')),
                     Nodes=[dict(X=int(n.get('X')), Y=int(n.get('Y'))) for n in z.findall('node')])
                for z in data('zones/'+name).findall('zone')
                if name == 'no_landing' or z.find("stat[@name='castleId'][@val='1']") is not None]

    door = data('Doors').find("door[@id='19210001']")
    manager = data('spawns/Castles/Gludio').find(".//npc[@id='35101']")
    batch = json.loads((Path(sys.argv[2])/'data/stats/npcs/35000-35099.xml.json').read_text())
    flag, = [node for node in batch['children'] if node.get('attrs', {}).get('id') == '35062']
    flag.pop("tail", None)
    relic, = [node for node in batch['children'] if node.get('attrs', {}).get('id') == '35063']
    relic.pop("tail", None)
    spawn = data('spawns/Castles/Gludio').find(".//npc[@id='35063']")
    guards, = [p for p in archive.namelist() if p.endswith('/game/castle_siege_guards.sql')]
    rows = [list(map(int, row.split(','))) for row in re.findall(r'(?m)^\(1,([0-9,-]+),0\)', archive.read(guards).decode())]
    def source(name):
        path, = [p for p in archive.namelist() if p.endswith('/'+name)]
        return archive.read(path).decode()
    siege = source('config/Siege.ini')
    towers = [list(map(int, row.split(','))) for kind in ('Control', 'Flame')
              for row in re.findall(r'(?m)^Gludio'+kind+r'Tower[0-9]+=([0-9,-]+)', siege)]
    prices = {k+lvl:int(v) for k,lvl,v in re.findall(r'(\w+)UpgradePriceLvl(\d+)\s*=\s*(\d+)',source('config/Feature.ini'))}
    def ticket_row(name):
        lines = source('MercTicketManager.java').split(name+' =')[1].splitlines()
        return [int(x) for x in re.findall(r'\d+',next(l for l in lines if '// Gludio' in l))]
    tickets = ticket_row('ITEM_IDS')
    npc_ids = ticket_row('NPC_IDS')
    mobile = source('SiegeGuards.java').split('int[] MERCENARIES =')[1].split('};')[0]
    mobile = set(map(int,re.findall(r'\d+',mobile)))
    offers = {int(i.get('id')): (int(i.get('price')), group) for group in (1,2,4,5,6)
              for i in data('buylists/035102'+str(group)).findall('item')}
    if len(tickets)!=52 or len(npc_ids)!=52 or set(tickets)!=offers.keys():
        raise ValueError('incomplete Gludio tickets')
    contracts = [dict(Item=t, NPC=npc_ids[i], Mobile=npc_ids[i] in mobile, Price=offers[t][0], Group=offers[t][1]) for i,t in enumerate(tickets)]
    ids = {str(r[1]) for r in rows} | {str(t['NPC']) for t in contracts}
    officials = [[int(n.get(k)) for k in ('id','x','y','z','heading')] for n in data('spawns/Castles/Gludio').findall('.//npc') if n.get('id') in ('35100','35102')]
    traps = {z.get('id'):dict(Min=int(z.get('minZ')),Max=int(z.get('maxZ')),Nodes=[dict(X=int(n.get('X')),Y=int(n.get('Y'))) for n in z.findall('node')]) for z in data('zones/castle_trap') if z.get('id') in ('70017','70018','70019','70020')}
    artillery = {}
    for sid, owner in ((4079, 13), (4230, 299), (5110, 448), (5111, 448)):
        lo = sid // 100 * 100
        x = data(f'stats/skills/{lo:05d}-{lo+99:05d}').find(f"skill[@id='{sid}']")
        artillery[sid] = {k:int(x.findtext(k, '0')) for k in ('castRange', 'hitTime', 'effectRange', 'power',
                           'reuseDelay', 'affectRange', 'itemConsumeId', 'itemConsumeCount')}
        artillery[sid]['Owner'] = owner
        target = x.find('.//target[@npcId]')
        if target is not None:
            artillery[sid]['Doors'] = [int(i) for i in target.get('npcId').split(',') if i.startswith('1921')]
    blocked = [dict(Min=int(z.get('minZ')), Max=int(z.get('maxZ')),
                    Nodes=[dict(X=int(n.get('X')), Y=int(n.get('Y'))) for n in z.findall('node')])
               for z in data('zones/dummy').findall('zone') if z.get('id') == '51101']
    enchant = {}
    for row in data('EnchantSkillTreeData').findall('skill'):
        enchant.setdefault(int(row.get('id')), []).append(row)
    summons, trees, parents = [], {}, {}
    for path in sorted(archive.namelist()):
        if not path.endswith('.xml'):
            continue
        if '/dist/game/data/stats/skills/' in path:
            raw = archive.read(path)
            if b'name="Summon"' not in raw:
                continue
            for skill in ET.fromstring(raw).findall('skill'):
                effect = skill.find("effects/effect[@name='Summon']")
                if effect is None:
                    continue
                tables = {t.get('name'): t.text.split() for t in skill.findall('table')}
                for i in range(int(skill.get('levels'))):
                    def scalar(node, key, default=0):
                        val = node.findtext(key, str(default)).strip()
                        return int(tables[val][i] if val.startswith('#') else val)
                    spec = {k: scalar(skill, k) for k in ('hitTime', 'reuseDelay', 'mpConsume',
                            'mpInitialConsume', 'itemConsumeCount', 'itemConsumeId', 'castRange', 'effectRange')}
                    spec.update({k: scalar(effect, k) for k in ('npcId', 'consumeItemId', 'consumeItemCount', 'consumeItemInterval')})
                    spec.update(ID=int(skill.get('id')), Rank=i+1, LifeTime=scalar(effect, 'lifeTime', 3600),
                                Siege=skill.find(".//player[@canSummonSiegeGolem='true']") is not None,
                                Corpse=skill.find("effects/effect[@name='ConsumeBody']") is not None)
                    summons.append(spec)
                sid = int(skill.get('id'))
                upgraded = skill.find("enchant1effects/effect[@name='Summon']")
                if upgraded is not None:
                    base = spec
                    for row in enchant[sid]:
                        rank = int(row.get('level'))
                        i = rank - 101
                        spec = dict(base, Rank=rank, Base=int(row.get('baseLevel')),
                                    Previous=int(row.get('minSkillLevel')), SP=int(row.get('sp')),
                                    XP=int(row.get('exp')), Rates=[int(row.get('rate'+str(l))) for l in range(76,81)])
                        spec.update({k: scalar(upgraded, k) for k in ('npcId', 'consumeItemId', 'consumeItemCount', 'consumeItemInterval')})
                        spec['LifeTime'] = scalar(upgraded, 'lifeTime', 3600)
                        summons.append(spec)
        if '/dist/game/data/stats/players/skillTrees/' in path:
            for tree in ET.fromstring(archive.read(path)).findall("skillTree[@type='classSkillTree']"):
                cid = int(tree.get('classId'))
                parents[cid] = int(tree.get('parentClassId', -1))
                trees[cid] = tree.findall('skill')
    # RequestActionUse resolves commands by parameter name on the current NPC.
    keys = {36:'RangeDebuff', 39:'RangeDD', 42:'HealMagic', 43:'DDMagic', 44:'DDMagic',
            45:'HealMagic', 46:'DDMagic', 47:'DDMagic', 48:'DDMagic', 1003:'PhysicalSpecial',
            1004:'Buff', 1005:'DDMagic', 1006:'Heal', 1007:'Buff1', 1008:'Buff2', 1009:'DDMagic',
            1010:'Buff1', 1011:'Buff2', 1012:'DDMagic', 1013:'DeBuff1', 1014:'DeBuff2', 1015:'Heal',
            1016:'PhysicalSpecial1', 1017:'PhysicalSpecial2', 1031:'PhysicalSpecial1', 1032:'PhysicalSpecial2',
            1033:'PhysicalSpecial3', 1034:'PhysicalSpecial1', 1035:'PhysicalSpecial2', 1036:'PhysicalSpecial1',
            1037:'PhysicalSpecial2', 1038:'PhysicalSpecial3'}
    commands = {4025:45,4068:48,4137:43,4138:39,4139:44,4259:36,4260:47,4261:46,4378:42,
                **{4699+i:1007+i for i in range(9)}, 4708:1017,4709:1016,**{4710+i:1003+i for i in range(4)},
                **{5135+i:1031+i for i in range(5)},5140:1038,5141:1037,5142:1036}
    def ability(x, level):
        tables = {t.get('name'): t.text.split() for t in x.findall('table')}
        def value(raw):
            return float(tables[raw][level-1] if raw.startswith('#') else raw)
        result = {k:int(value(x.findtext(k,'0').strip())) for k in (
            'hitTime','reuseDelay','castRange','effectRange','affectRange','mpConsume','mpInitialConsume',
            'hpConsume','coolTime','magicLevel','abnormalLevel','abnormalTime','activateRate','blowChance','power')}
        result.update(ID=int(x.get('id')), Rank=level, Target=x.findtext('targetType'),
                      StaticReuse=x.findtext('staticReuse')=='true',
                      Group=x.findtext('abnormalType',''), Magic=x.findtext('isMagic')=='1', Stats={})
        for effect in x.findall('effects/effect'):
            if effect.get('name') == 'DamOverTime':
                result['Ticks'] = int(effect.get('ticks'))
            for param in effect:
                if param.tag == 'dispel':
                    result['Dispel'] = param.text.split(';')
                elif param.text:
                    result['Stats'][param.get('stat',param.tag)] = value(param.text.strip())
        return result
    powers, definitions = {}, {}
    for sid in commands:
        lo = sid//100*100
        definitions[sid] = data(f'stats/skills/{lo:05d}-{lo+99:05d}').find(f"skill[@id='{sid}']")
    wanted = {r['npcId'] for r in summons} | {12311,12312,12526,12527}
    for lo in sorted({i//100*100 for i in wanted}):
        for npc in data(f'stats/npcs/{lo:05d}-{lo+99:05d}').findall('npc'):
            nid = int(npc.get('id'))
            if nid not in wanted:
                continue
            for ref in npc.findall('parameters/skill'):
                sid = int(ref.get('id'))
                if sid not in commands:
                    continue
                cmd = commands[sid]
                assert keys[cmd] == ref.get('name')
                powers.setdefault(nid,{})[cmd] = ability(definitions[sid],int(ref.get('level')))
    lessons = {}
    ids_summon = {s['ID'] for s in summons}
    for cid in trees:
        choices = []
        ancestor, seen = cid, set()
        while ancestor in trees and ancestor not in seen:
            seen.add(ancestor)
            for x in trees[ancestor]:
                if int(x.get('skillId')) in ids_summon and x.get('learnedByNpc') == 'true':
                    choices.append(dict(ID=int(x.get('skillId')), Level=int(x.get('skillLevel')),
                                        Cost=int(x.get('levelUpSp')), Required=int(x.get('getLevel')), NPC=True,
                                        Books=[dict(ID=int(b.get('id')), Count=int(b.get('count'))) for b in x.findall('item')]))
            ancestor = parents[ancestor]
        if choices:
            lessons[cid] = sorted(choices, key=lambda x: (x['ID'], x['Level']))
    spells = {}
    for skill in data('stats/skills/04000-04099'):
        if skill.get('id') in ('4026','4027'):
            spells[skill.get('id')] = [int(skill.findtext(tag,'0')) for tag in ('castRange','hitTime','mpConsume','reuseDelay','affectRange','power','effects/effect/power','magicLevel','elementPower','effectRange')]
    templates = [n for n in batch['children'] if n.get('attrs', {}).get('id') in ids]
    for npc in templates:
        npc.pop('tail', None)
        for stats in npc.get('children', []):
            for speed in stats.get('children', []):
                if speed.get('tag') == 'speed':
                    for motion in speed.get('children', []):
                        if 'ground' in motion.get('attrs', {}):
                            motion['attrs']['ground'] = str(round(float(motion['attrs']['ground'])))
    walls = []
    for node in data('Doors'):
        if 19210001 <= int(node.get('id', 0)) <= 19210009:
            corners = [list(map(int, node.get('node'+str(i)).split(','))) for i in range(1,5)]
            walls.append(dict(ID=int(node.get('id')), HP=int(node.get('baseHpMax')), Defence=int(node.get('basePDef')),
                              Z=int(node.get('nodeZ')), Height=int(node.get('height')), Corners=corners))
    result = dict(Powers=powers, Summons=summons, Lessons=lessons, Artillery=artillery, NoCannon=blocked, Spells=spells, Officials=officials, Towers=towers, Contracts=contracts, Prices=prices, Hall=zones('castle_hall'), Traps=traps, Guards=rows, Templates=templates, Walls=walls, Flag=flag, Relic=relic, Spawn=[int(spawn.get(k)) for k in ('x','y','z','heading')], Zone=zones('castle_siege'), HQ=zones('castle_hq'), NoLanding=zones('no_landing'),
                  Gate=list(map(int, door.get('pos').split(','))),
                  HP=int(door.get('baseHpMax')), Defence=int(door.get('basePDef')),
                  Manager=[int(manager.get(k)) for k in ('x','y','z','heading')])
    (Path(sys.argv[2])/'data/gludio.json').write_text(json.dumps(result))
