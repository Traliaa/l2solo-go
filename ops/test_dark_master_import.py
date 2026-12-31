"""Keep the imported CT0 dark master pages in sync with dark_fighters.go."""
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from zipfile import ZipFile


class DarkMasters(unittest.TestCase):
    def test_import_promotion_pages(self):
        importer = Path(__file__).resolve().parents[1] / 'scripts/import-ct0.py'
        with tempfile.TemporaryDirectory() as tmp:
            archive = Path(tmp) / 'fixture.zip'
            target = Path(tmp) / 'game'
            folder = 'data/scripts/village_master/DarkElfChange1'
            expected = {f'{npc}-{n:02}.html' for npc in (30290, 30297, 30462)
                        for n in range(1, 34)}
            with ZipFile(archive, 'w') as z:
                z.writestr('dist/game/data/geodata/16_16.l2j', b'x')
                z.writestr('dist/game/data/stats/players/templates/DarkElf/Fighter.xml', b'<x/>')
                for name in sorted(expected | {'30290-34.html', '30291-31.html', '30290-31.java'}):
                    z.writestr(f'dist/game/{folder}/{name}', name)
            subprocess.run([sys.executable, str(importer), str(archive), str(target)],
                           check=True, stdout=subprocess.PIPE)
            self.assertEqual({p.name: p.read_text() for p in (target / folder).iterdir()},
                             {name: name for name in expected})
