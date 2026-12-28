"""Audit CT0 0.1.27 monster skill references and direct spread modifiers offline."""
import argparse
import hashlib
from pathlib import Path
import re
from xml.etree import ElementTree as ET
from zipfile import ZipFile

PATCH = "b7943ad9bb368c1fd1bbfe454638e4dc221b3c5202b52ae75ab93ffb51898795"
STAT = re.compile(rb"random[_ -]?(?:damage|dmg|dam)|rnd[_ -]?(?:dam|dmg)", re.I)


def check(archive):
    skills, assigned, hands, weapons = set(), [], {}, {}
    java = set()
    for path in archive.namelist():
        if path.endswith(".java"):
            # A new direct stat reference needs review even without an XML effect.
            if re.search(rb"\b(?:RANDOM_DAMAGE|randomDamage)\b", archive.read(path)):
                java.add(Path(path).name)
            continue
        if not path.endswith(".xml") or "/dist/game/data/stats/" not in path:
            continue
        group = path.split("/dist/game/data/stats/", 1)[1].split("/", 1)[0]
        if group not in {"skills", "npcs", "items", "augmentation"}:
            continue
        raw = archive.read(path)
        if group in {"skills", "augmentation"}:
            if STAT.search(raw):
                raise ValueError(f"review possible spread modifier in {group}/{Path(path).name}")
            if group == "skills":
                skills.update(int(s.attrib["id"]) for s in ET.fromstring(raw).findall("skill"))
        elif group == "npcs":
            for npc in ET.fromstring(raw).findall("npc[@type='Monster']"):
                assigned.extend(int(s.attrib["id"]) for s in npc.findall("skillList/skill"))
                equipment = npc.find("equipment")
                hands[int(npc.attrib["id"])] = int(equipment.get("rhand", "0")) if equipment is not None else 0
        else:
            for item in ET.fromstring(raw).findall("item[@type='Weapon']"):
                value = item.findtext(".//stat[@type='randomDamage']")
                if value is not None:
                    weapon_id = int(item.attrib["id"])
                    if weapons.setdefault(weapon_id, value) != value:
                        raise ValueError(f"conflicting spread for weapon {weapon_id}")

    if java != {"Creature.java", "Stat.java", "DocumentItem.java"}:
        raise ValueError(f"review Java stat references: {sorted(java)}")
    if set(assigned) - skills:
        raise ValueError("unresolved monster skill references")
    counts = len(skills), len(hands), len(assigned), len(set(assigned)), len(weapons)
    if counts != (2700, 2537, 15200, 347, 1216):
        raise ValueError(f"incomplete CT0 audit: {counts}")
    # Positive control: Goblin has an item stat. This is not a skill effect.
    if hands[20003] != 4 or weapons[4] != "20":
        raise ValueError("unexpected Goblin weapon definition")
    print("skills, monsters, links, distinct linked skills, weapons with spread:", counts)
    print("No explicit skill or augmentation spread modifiers found.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    args = parser.parse_args()
    with args.archive.open("rb") as source:
        digest = hashlib.sha256()
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
        if digest.hexdigest() != PATCH:
            parser.error("expected the verified CT0 0.1.27 patch")
        with ZipFile(source) as bundle:
            check(bundle)
