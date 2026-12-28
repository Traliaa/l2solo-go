from io import BytesIO
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from zipfile import ZipFile

from observer_icons import PNG, resolve
from convert_datapack import convert, parse, restore


class Fixtures:
    def __init__(self):
        self.files = {}

    def add(self, name, text):
        self.files[name] = convert(parse(text.encode()))

    def read(self, name):
        return restore(self.files[name])


class IconTest(unittest.TestCase):
    def test_links(self):
        definitions = Fixtures()
        bank = dict(ids={'skill1': 0, '5': 1}, names={}, images=['a', 'b'])
        with ZipFile(BytesIO(), 'w') as archive, TemporaryDirectory() as export:
            definitions.add('stats/skills/s.xml', """
            <list>
              <skill id="2" name="alias"><icon>icon.skill0001</icon></skill>
              <skill id="3" name="levels"><table name="#i">Icon.Foo Icon.Bar</table><icon>#i</icon></skill>
              <skill id="4" name="local"><icon>icon.bar</icon></skill>
              <skill id="5"><icon>icon.skill0000</icon></skill>
              <skill id="1" name="existing"><icon>Icon.Foo</icon></skill>
            </list>""")
            archive.writestr('dist/game/data/skill icons/Texture/foo.png', PNG+b'foo')
            path = Path(export) / 'Bar.PNG'
            path.write_bytes(PNG+b'bar')
            rows = resolve(archive, bank, definitions, Path(export))
            self.assertEqual(bank['ids'], {'skill1': 0, '5': 1, 'skill2': 0, 'skill3': 2, 'skill4': 3})
            self.assertEqual(rows[-1][-1], 'Нет изображения')
            resolve(archive, bank, definitions, Path(export))
            self.assertEqual(len(bank['images']), 4)
            path.write_bytes(b'bad')
            with self.assertRaises(ValueError):
                resolve(archive, bank, definitions, Path(export))

    def test_supplement(self):
        import hashlib
        from unittest.mock import patch

        definitions = Fixtures()
        bank = dict(ids={'1': 0}, names={}, images=['old'])
        with ZipFile(BytesIO(), 'w') as archive, TemporaryDirectory() as directory:
            definitions.add('stats/items/i.xml', """
            <list>
              <item id="1" name="old"><set name="icon" val="icon.foo"/></item>
              <item id="2" name="new"><set name="icon" val="icon.foo"/></item>
              <item id="9162" name="sign"><set name="icon" val="icon.sign_i00"/></item>
            </list>""")
            definitions.add('stats/skills/s.xml', """
            <list>
              <skill id="2" name="shared"><icon>icon.foo</icon></skill>
              <skill id="3" name="unverified"/>
              <skill id="4" name="empty"><icon>icon.skill0000</icon></skill>
            </list>""")
            pack = Path(directory) / 'pack.zip'
            with ZipFile(pack, 'w') as z:
                for name in ('foo', 'etc_sign_i00', 'skill0003', 'skill0000'):
                    z.writestr('root/Icon/Texture/'+name+'.png', PNG+name.encode())
                z.writestr('root/BranchIcon/Texture/foo.png', PNG+b'other')
            with self.assertRaises(ValueError):
                resolve(archive, bank, definitions, pack=pack)
            with patch('observer_icons.PACK_SHA256', hashlib.sha256(pack.read_bytes()).hexdigest()):
                rows = resolve(archive, bank, definitions, pack=pack)
            self.assertEqual(bank['ids'], {'1': 0, '2': 1, '9162': 2, 'skill2': 1})
            self.assertNotIn('foo', bank['names'])
            self.assertEqual([r[7] for r in rows], ['foo', 'etc_sign_i00', 'foo', '', ''])

    def test_preview_provenance(self):
        definitions = Fixtures()
        bank = dict(ids={'1': 0, '2': 0, '3': 1, 'skill8': 1}, names={}, images=['a', 'b'])
        with ZipFile(BytesIO(), 'w') as archive:
            definitions.add('stats/items/i.xml', """
            <list>
              <item id="1"><skills><skill id="5"/><skill id="6"/><skill id="7"/><skill id="8"/></skills></item>
              <item id="2"><skills><skill id="5"/></skills></item>
              <item id="3"><skills><skill id="6"/></skills></item>
              <item id="4"><skills><skill id="7"/></skills></item>
            </list>""")
            definitions.add('stats/skills/s.xml', """
            <list><skill id="5"/><skill id="6"/><skill id="7"/><skill id="8"/>
              <skill id="9"><table name="#i">icon.skill0000 icon.unknown icon.late</table><icon>#i</icon></skill>
            </list>""")
            archive.writestr('dist/game/data/skill icons/Texture/late.png', PNG+b'late')
            resolve(archive, bank, definitions)
            self.assertEqual(bank['skillArt'], {'5': dict(index=0, items=['1', '2']), '9': dict(index=2, level=3)})
            self.assertNotIn('skill5', bank['ids'])
