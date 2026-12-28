import unittest
import xml.etree.ElementTree as ET

from observer_npc_skills import npc_index, npc_summary


class NpcSkillsTest(unittest.TestCase):
    def test_sources_and_ranks(self):
        skill = ET.fromstring('<skill id="4001" levels="2"/>')
        npc = ET.fromstring('''<npc id="2" name="Test" level="20" type="GrandBoss">
          <skillList><skill id="4001" level="1"/><skill id="4001" level="1"/></skillList>
          <parameters><skill name="Attack" id="4001" level="1"/></parameters>
          <ai><skill primaryId="1"/></ai>
        </npc>''')
        other = ET.fromstring('<npc id="1" level="10" type="Monster"/>')
        index = npc_index([npc, other], {4001: skill}, {2: [4001, (4001, 2)], 1: [4001]}, {2: [(4001, 2)]})
        self.assertEqual(index['links'][4001], [[1, 1, 4], [2, 1, 7], [2, 2, 12]])
        self.assertEqual(index['records'][2], ['Test', 20, 'GrandBoss'])
        self.assertEqual(index['records'][1], ['Monster', 10, 'Monster'])
        self.assertEqual(npc_index([], {}, {}, {}), {'records': {}, 'links': {}})
        for casts in ({2: [(4001, 0)]}, {2: [(4001, 3)]}, {3: [4001]}, {2: [4002]}):
            with self.assertRaises(ValueError):
                npc_index([npc], {4001: skill}, casts, {})
        with self.assertRaises(ValueError):
            npc_index([npc, npc], {4001: skill}, {}, {})

    def test_chest_rounding_and_default_level(self):
        chests = [ET.fromstring(f'<npc id="{level}" level="{level}" type="Chest"/>')
                  for level in [1, 24, 25, 115]]
        chests.append(ET.fromstring('<npc id="50008"><skillList><skill id="5186" level="2"/></skillList></npc>'))
        index = npc_index(chests, {4143: ET.fromstring('<skill levels="10"/>')}, {}, {})
        self.assertEqual(index['links'], {4143: [[1, 1, 4], [24, 2, 4], [25, 3, 4], [115, 10, 4]]})
        self.assertEqual(index['records'][50008][1], 85)

    def test_summaries(self):
        skill = ET.fromstring('''<skill id="4408"><table name="#hp">1 0.25 1</table>
            <targetType>SELF</targetType><effects><effect name="Buff"><mul stat="maxHp">#hp</mul>
            </effect></effects></skill>''')
        for text in npc_summary(skill):
            self.assertIn('maxHp ×1 / 0.25 / 1', text)
        self.assertIn('Закен', npc_summary(ET.fromstring('<skill id="4217"/>'))[1])
        self.assertIn('нет явного эффекта', npc_summary(ET.fromstring('<skill id="5047"/>'))[1])
