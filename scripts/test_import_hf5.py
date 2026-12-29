import io
import tempfile
import unittest
import xml.etree.ElementTree as ET

import import_hf5 as hf


class TestImport(unittest.TestCase):
    def test_ids(self):
        item = ET.fromstring('<item id="57" name="Coin"><set name="price" val="1"/></item>')
        row = hf.record('items', 'coins.xml', item)
        self.assertEqual(row[:3], ('items', 57, 'Coin'))
        self.assertEqual(row[5], '{"price": "1"}')
        npc = ET.fromstring('<npc id="57" type="L2Monster"><stats><vitals hp="45"/></stats></npc>')
        self.assertEqual(hf.record('npcs', 'npc.xml', npc)[5], '{"vitals.hp": "45"}')
        self.assertEqual(hf.record('classes', 'classes.xml', ET.fromstring('<class classId="0"/>'))[1], 0)
        with self.assertRaises(KeyError):
            hf.record('items', 'bad.xml', ET.fromstring('<item/>'))

    def test_missing_source(self):
        with tempfile.TemporaryDirectory() as repo, self.assertRaises(RuntimeError):
            hf.prepare(repo, io.StringIO())
