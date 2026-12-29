"""Extend a private CT0 JSON pack with original quest pages and numeric spawn rows."""
import json
from pathlib import Path
import re
import sys
import zipfile

root = Path(sys.argv[2]) / "data"
if not (root / "scripts/quests/Q00216_TrialOfTheGuildsman").is_dir():
    raise SystemExit("Expected the CT0 professions pack")
with zipfile.ZipFile(sys.argv[1]) as archive:
    raids = {}
    for entry in archive.namelist():
        match = re.search(r"/dist/game/data/(scripts/quests/Q00(?:234|235|241|242|246|247|348|373)_\w+/[\w-]+\.htm[l]?)$", entry)
        if match:
            dest = root / match[1]
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(archive.read(entry))
        if entry.endswith(("/raidboss_spawnlist.sql", "/grandboss_data.sql")):
            for row in archive.read(entry).decode().splitlines():
                match = re.match(r"^\((25035|25054|25126|25220|25325|29020),([\d, -]+)\)", row)
                if match:
                    raids[match[1]] = [int(x) for x in match[2].split(",")]
    if len(raids) != 6:
        raise SystemExit("Incomplete CT0 boss data")
    (root / "destiny.json").write_text(json.dumps(raids, sort_keys=True))
