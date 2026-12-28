import unittest
import xml.etree.ElementTree as ET

from observer_media import skill_text, training_index


class SkillMediaTest(unittest.TestCase):
    def test_description(self):
        def read(content):
            parser = ET.XMLParser(target=ET.TreeBuilder(insert_comments=True))
            return skill_text(ET.fromstring('<skill>'+content+'</skill>', parser=parser))

        self.assertEqual(read('<!-- Increases maximum HP. --><icon/><!-- Magic Skill -->'),
                         ['Increases maximum HP.'])
        self.assertEqual(read('<!-- Level 1 (+1 Time): Enchanted. --><icon/><!-- Static Skill -->'), [])
        self.assertEqual(read('<!-- Level 1: A --><!-- Level 2: B -->'), ['Level 1: A', 'Level 2: B'])

    def test_ranks_and_special_trees(self):
        trees = ET.fromstring("""
        <list>
          <skillTree type="classSkillTree" classId="0">
            <skill skillId="5" skillLevel="2" getLevel="3"/>
            <skill skillId="5" skillLevel="1" getLevel="1" autoGet="true"/>
          </skillTree>
          <skillTree type="classSkillTree" classId="1" parentClassId="0">
            <skill skillId="5" skillLevel="3" getLevel="20"/>
          </skillTree>
          <skillTree type="pledgeSkillTree">
            <skill skillId="6" skillLevel="1" getLevel="5"/>
          </skillTree>
        </list>""")
        classes = {'0': 'Starter', '1': 'Warrior'}
        data = training_index(classes, trees)
        self.assertEqual(data['parents'], {'0': None, '1': '0'})
        self.assertEqual(data['skills']['5'][0]['ranks'], [[1, 1, True], [2, 3, False]])
        self.assertEqual(data['skills']['5'][1]['ranks'], [[3, 20, False]])
        self.assertIsNone(data['skills']['6'][0]['classId'])
        for parent in ['1', '999']:
            trees[0].set('parentClassId', parent)
            with self.assertRaises(ValueError):
                training_index(classes, trees)
