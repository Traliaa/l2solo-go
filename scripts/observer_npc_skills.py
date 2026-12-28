"""Private CT0 0.1.27 NPC reverse index and factual fallback descriptions."""
from collections import defaultdict
import xml.etree.ElementTree as ET


# Non-NPC roles within the 4000 series in skillClassSQL, CT0 0.1.27.
OTHER_ROLES = {
    4025, 4068, 4079, 4121, *range(4137, 4141), 4230, 4233, 4259, 4260, 4261, 4289, 4378,
    4468, 4469, 4471, 4472, 4474, 4475, 4477, 4484, 4485, 4489, 4490, 4492, 4493,
    *range(4699, 4719), 5038, 5104, 5105, 5110, 5111, *range(5123, 5143),
    *range(5144, 5178), *range(5186, 5202),
}


def is_npc_skill(code):
    return 4000 <= code < 5300 and code not in OTHER_ROLES


# Casts outside the NPC templates. Values are skill ranks, not caster levels.
# Keep separate from skillList and named AI parameters, which need not be cast.
SCRIPT_CASTS = {
    # AI bosses and their minions (QueenAnt, Orfen, Antharas, Baium, Zaken).
    29003: [4020, 4024],
    29014: [4064],
    29018: [4516],
    29019: [4106, 4107, 4108, 4109, (4110, 2), 4111, 4112, 4113, 4125,
            4239, 4240, 4241, 4258, 5092, 5093],
    29070: [5042],
    29020: [4127, 4128, 4129, 4130, 4131, 4135, 4136, 4258],
    29021: [4132, 4133],
    29022: [*range(4216, 4225), 4227, 4242, 4258],
    # Valakas, Frintezza and Scarlet, Venom, Sailren's cinematic actor.
    29028: [*range(4680, 4687), 4688, 4689, 4690, 4258, *((4691, r) for r in range(1, 5))],
    29045: [(5008, r) for r in range(1, 6)],
    29046: [5017],
    29047: [5017],
    29054: [4995, 4996],
    32110: [5090],
    # PrimevalIsle, FairyTrees and DevastatedCastle.
    18345: [5085],
    18346: [5086],
    27189: [4243],
    35410: [4235],
    20213: [4161], 20221: [4161],  # SummonPc.java
    # ArenaManager and quests 365, 421, 501, 609, 615.
    31225: [4380], 31226: [4380], 30092: [4082], 30747: [4167],
    30759: [4082], 30757: [4083], 31372: [4548], 31379: [4548],
    **{npc: [4243] for npc in range(27185, 27189)},
    **{npc: [4547] for npc in (
        21350, 21351, 21353, 21354, 21355, 21357, 21358, 21360, 21361, 21362,
        21364, 21365, 21366, *range(21368, 21376),
        21324, 21325, 21327, 21328, 21329, 21331, 21332, 21334, 21335, 21336,
        21338, 21339, 21340, *range(21342, 21350))},
    # CastleCourtMagician, Q00125 and Q00230.
    **{npc: [5109] for npc in range(35648, 35657)},
    **{npc: [5089] for npc in range(32119, 32122)},
    **{npc: [4126] for npc in range(30635, 30641)},
}
# SupportMagic bypass in Newbie Guide HTML. 4338 is cast by the player.
for guide in (30598, 30599, 30600, 30601, 30602, 31076, 31077):
    SCRIPT_CASTS[guide] = list(range(4322, 4332))
# CastleChamberlain.java, both tiers of the castle support menu.
for chamberlain in (35100, 35142, 35184, 35226, 35274, 35316, 35363, 35509, 35555):
    SCRIPT_CASTS[chamberlain] = [
        (4342, 2), (4343, 3), (4344, 3), (4345, 3), (4346, 4), (4347, 2), (4347, 6),
        (4348, 2), (4348, 6), 4349, (4349, 2), 4350, (4350, 4), (4351, 2), (4351, 6),
        4352, (4352, 2), (4353, 2), (4353, 6), 4354, (4354, 4), 4355, 4356, 4357,
        4358, (4358, 3), 4359, 4360]


# MagicSkillUse broadcasts only. These actors display the skill without
# applying it. AbstractSagaQuest uses _npc[0] and tablets _npc[5..10].
ANIMATIONS = {
    **{npc: [(4339, 1)] for npc in (
        30174, 30175, 30176, 30191, 30702, 30832, 30849, 30850, 30852, 30853,
        31327, 31336, 31339, 31580, 31581, 31582, 31592, 31594, 31603, 31605)},
    **{npc: [(4546, 1)] for npc in range(31646, 31660)},
    29053: [(5004, 1)],  # Frintezza.java, Scarlet dummy
    29045: [(5006, 1), *((5007, rank) for rank in range(1, 6))],
    32045: [(5073, 5)],  # Q00120, bookshelf
}


def npc_index(npcs, skills, casts=SCRIPT_CASTS, animations=ANIMATIONS):
    records, links = {}, defaultdict(list)
    for npc in npcs:
        code = int(npc.attrib['id'])
        if code in records:
            raise ValueError(f'duplicate NPC {code}')
        level = int(npc.get('level', '85'))  # NpcData.java default, including SchemeBuffer
        kind = npc.get('type', 'Folk')
        records[code] = [npc.get('name') or kind, level, kind]
        refs = defaultdict(int)
        for tag, flag in [('skillList', 1), ('parameters', 2)]:
            for ref in npc.findall(tag+'/skill'):
                refs[int(ref.attrib['id']), int(ref.attrib['level'])] |= flag
        if kind == 'Chest':
            # Chest.java uses Math.round(level / 10f), clamped to ranks 1..10.
            refs[4143, max(1, min(10, (level+5)//10))] |= 4
        for cast in casts.get(code, []):
            refs[cast if isinstance(cast, tuple) else (cast, 1)] |= 4
        for animation in animations.get(code, []):
            refs[animation] |= 8
        for (skill, rank), source in sorted(refs.items()):
            if not is_npc_skill(skill):
                continue
            if skill not in skills or not 1 <= rank <= int(skills[skill].attrib['levels']):
                raise ValueError(f'invalid NPC {code} skill {skill}/{rank}')
            links[skill].append([code, rank, source])
    if (casts.keys() | animations.keys()) - records.keys():
        raise ValueError('missing scripted NPC')
    for rows in links.values():
        rows.sort(key=lambda r: (records[r[0]][1], records[r[0]][0], r[0], r[1]))
    return dict(records=records, links=links)


EFFECTS = {
    'PhysicalDamage': 'Наносит физический урон', 'MagicalDamage': 'Наносит магический урон',
    'MagicalDamageMp': 'Наносит урон MP', 'FatalBlow': 'Наносит удар типа Blow',
    'HpDrain': 'Поглощает HP цели', 'Heal': 'Восстанавливает HP',
    'HealPercent': 'Восстанавливает долю HP', 'HealOverTime': 'Постепенно восстанавливает HP',
    'ManaHealOverTime': 'Постепенно восстанавливает MP', 'ManaHealPercent': 'Восстанавливает долю MP',
    'ManaDamOverTime': 'Постепенно снижает MP', 'CpHeal': 'Восстанавливает CP',
    'Buff': 'Изменяет характеристики', 'Debuff': 'Ослабляет цель',
    'DefenceTrait': 'Изменяет сопротивление', 'Grow': 'Изменяет размер',
    'TargetMeProbability': 'Может переключить цель на применившего навык',
    'TargetMe': 'Переключает цель на применившего навык', 'TargetCancel': 'Сбрасывает цель',
    'DispelBySlot': 'Снимает заданные эффекты', 'DispelBySlotProbability': 'Может снять заданные эффекты',
    'DispelByCategory': 'Снимает эффекты выбранной категории', 'DispelAll': 'Снимает эффекты',
    'DeathLink': 'Сила атаки зависит от оставшихся HP', 'Petrification': 'Обращает цель в камень',
    'MaxHp': 'Изменяет максимум HP', 'SummonCubic': 'Призывает кубик',
    'ConsumeBody': 'Поглощает тело', 'TeleportToTarget': 'Перемещает к цели',
    'Mute': 'Блокирует магические навыки', 'PhysicalMute': 'Блокирует физические навыки',
    'ImmobileBuff': 'Ограничивает движение',
}
TARGETS = {'ONE': 'одна цель', 'SELF': 'на себя', 'AURA': 'вокруг NPC', 'AREA': 'область',
           'CLAN': 'клан', 'CLAN_MEMBER': 'член клана', 'FRONT_AREA': 'область впереди',
           'FRONT_AURA': 'перед NPC', 'BEHIND_AURA': 'позади NPC', 'CORPSE': 'тело', 'NONE': 'без цели'}
SPECIAL = {
    4161: ('Porta or Perum can pull the targeted player to its position.',
           'Порта или Перум может переместить выбранного игрока к себе.'),
    4339: ('A Saga quest displays this animation during a class change.',
           'При смене профессии в задании Saga воспроизводится анимация эликсира.'),
    4546: ('A Tablet of Vision displays this animation during a Saga quest.',
           'Табличка видений воспроизводит анимацию общения в задании Saga.'),
    4216: ('Zaken relocates one player to a random location.', 'Закен переносит одного игрока в случайную точку.'),
    4222: ('Zaken changes position during combat.', 'Закен меняет позицию в бою.'),
    5089: ('The Kaimu stones play a quest animation during The Name of Evil.',
           'Камни Каиму запускают анимацию задания The Name of Evil.'),
    5090: ('The cinematic actor plays an animation as Sailren appears.',
           'Сценический NPC воспроизводит анимацию появления Сайлрена.'),
    5109: ('The court magician displays the clan gate effect.',
           'Придворный маг показывает эффект клановых врат.'),
    4217: ('Zaken teleports nearby players to a random location and clears aggro on the main target.',
           'Закен переносит игроков в случайную точку и сбрасывает агрессию к основной цели.'),
    4235: ('During the siege Gustav attempts recall below 1/12 of his maximum HP.',
           'Во время осады Густав пытается применить отзыв, когда у него меньше 1/12 максимума HP.'),
}


def rank_value(skill, value):
    if not value.startswith('#'):
        return value
    values = next(((x.text or '').split() for x in skill.findall('table') if x.get('name') == value), [])
    if not values:
        return ''
    if len(set(values)) == 1:
        return values[0]
    # HP/MP tables include reductions between increases. Do not imply a
    # monotonic progression by displaying only the first and last value.
    if len(values) <= 24:
        return ' / '.join(values)
    return values[0]+' → '+values[-1]


def npc_summary(skill):
    code = int(skill.attrib['id'])
    if code in SPECIAL:
        return SPECIAL[code]
    if 4290 <= code <= 4302 and len(skill) and skill[0].tag is ET.Comment:
        race = skill[0].text.strip()
        return f'Passive race marker for {race}.', f'Пассивная отметка расы «{race}».'
    target = skill.findtext('targetType', 'NONE')
    en, ru = [], []
    for fx in skill.iter('effect'):
        name = fx.attrib['name']
        stats = []
        for x in fx:
            value = rank_value(skill, (x.text or '').strip())
            if x.get('stat'):
                sign = {'mul': '×', 'sub': '−', 'add': '+', 'set': '='}.get(x.tag, '')
                stats.append(x.get('stat')+(' '+sign+value if value else ''))
            elif x.tag in ('power', 'dispel') and value:
                stats.append(value.replace(';', ', '))
        if name == 'Debuff' and skill.findtext('abnormalType'):
            stats.append(skill.findtext('abnormalType'))
        if name == 'DefenceTrait':
            stats = [x.tag+' '+x.text.strip() for x in fx if isinstance(x.tag, str) and x.text]
        suffix = ' ('+', '.join(dict.fromkeys(stats))+')' if stats else ''
        en.append(name+suffix)
        ru.append(EFFECTS.get(name, name)+suffix)
    if not en:
        passive = skill.findtext('operateType') == 'P'
        en.append(('Passive' if passive else 'Active')+' skill with no explicit effect in the template')
        ru.append(('Пассивный' if passive else 'Активный')+' навык. В шаблоне нет явного эффекта')
    en.append('Target '+target)
    ru.append('Область применения — '+TARGETS.get(target, target))
    for prop, label in [('power', 'Мощность'), ('hitTime', 'Подготовка (мс)')]:
        ref = skill.findtext(prop, '')
        if ref.startswith('#'):
            span = rank_value(skill, ref)
            if span:
                en.append(('Power' if prop == 'power' else 'Cast time (ms)')+' by rank '+span)
                ru.append(label+' по рангам '+span)
        elif prop == 'power' and ref:
            en.append('Power '+ref)
            ru.append('Мощность '+ref)
    for key, eng, rus in [('castRange', 'Range', 'Дальность'), ('affectRange', 'Radius', 'Радиус'),
                          ('hitTime', 'Cast time (ms)', 'Подготовка (мс)'), ('abnormalTime', 'Duration (s)', 'Длительность (с)')]:
        value = skill.findtext(key, '')
        if value.isdigit() and int(value):
            en.append(eng+' '+value)
            ru.append(rus+' '+value)
    return '. '.join(en)+'.', '. '.join(ru)+'.'
