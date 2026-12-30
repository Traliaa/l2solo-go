"""Read only CT0 class trees. Optional input is verbose TestCareerWorld/training/skillAudit output."""
import argparse
import collections
import csv
from pathlib import Path
import re
import sys
import xml.etree.ElementTree as ET
import zipfile


TIERS = ("StartingClass", "1stClass", "2ndClass", "3rdClass")
GO = Path(__file__).resolve().parents[1] / "internal/interlude"


def trees(path):
    rows = {}
    classes = {}
    with zipfile.ZipFile(path) as archive:
        for name in archive.namelist():
            if "CT_0_Interlude" not in name or "/stats/players/skillTrees/" not in name:
                continue
            tier = name.split("/")[-2]
            if tier not in TIERS or not name.endswith(".xml"):
                continue
            tree, = ET.fromstring(archive.read(name)).findall("skillTree")
            cls = int(tree.attrib["classId"])
            if cls in classes:
                raise ValueError(name)
            classes[cls] = tier
            for node in tree.findall("skill"):
                a = node.attrib
                key = cls, int(a["skillId"]), int(a["skillLevel"])
                if key in rows:
                    raise ValueError(key)
                rows[key] = (tier, a["skillName"], int(a["getLevel"]),
                             int(a.get("levelUpSp", 0)), a.get("autoGet") == "true")
    if [list(classes.values()).count(t) for t in TIERS] != [9, 18, 31, 31]:
        raise ValueError("unexpected CT0 class trees")
    return rows


def observed(path):
    if not path:
        return {}
    result = {}
    complete = False
    with path.open() as stream:
        for line in stream:
            if "CT0_SKILLS " not in line:
                continue
            fields = line.split("CT0_SKILLS ", 1)[1].split()
            if fields == ["end"]:
                complete = True
                continue
            cls, skill, rank, level, sp, binding = fields
            key = int(cls), int(skill), int(rank)
            if key in result or complete:
                raise ValueError(key)
            result[key] = int(level), int(sp), binding
    if not complete or not result:
        raise ValueError("incomplete skill audit")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("--log", type=Path)
    parser.add_argument("--rows", action="store_true")
    args = parser.parse_args()
    observed_rows = observed(args.log)
    layouts = (GO / "passive.go").read_text().split("var passiveLayouts =", 1)[1].split("\n}", 1)[0]
    passive = set(map(int, re.findall(r'(\d+):\s*"', layouts)))
    # Reviewed omissions in firstCombatSkill, dwarfCombatSkill and the
    # combat loaders. Drop stale findings as soon as the ID appears there.
    gates = ("trainer.go", "profession_training.go", "profession_offense.go",
             "profession_strike.go", "passive.go", "skills.go", "stance.go")
    literals = set()
    for file in gates:
        literals.update(map(int, re.findall(r"\b[0-9]+\b", (GO / file).read_text())))
    gaps = {285, 1031, 1172, 302, 320, 248} - literals
    counts = collections.Counter()
    out = csv.writer(sys.stdout, delimiter="\t", lineterminator="\n")
    if args.rows:
        out.writerow("tier class id rank name level sp source learning binding effect".split())
    for key, row in sorted(trees(args.archive).items()):
        cls, skill, rank = key
        tier, name, level, sp, auto = row
        source = "auto" if auto else "npc"
        if not auto and level <= 1 and rank == 1 and skill != 1405:
            source = "initial"
        learning = "unknown"
        binding = "passive-layout" if skill in passive else "unknown"
        if skill in gaps and (tier == "1stClass" or cls in (55, 57, 117, 118)):
            learning = "no-training-route"
        if args.log:
            learning = "missing"
            if key in observed_rows:
                got_level, got_sp, binding = observed_rows[key]
                matches = level == got_level and (source != "npc" or sp == got_sp)
                learning = "listed" if matches else "mismatch"
        counts[tier, source, learning] += 1
        if args.rows:
            out.writerow((tier, cls, skill, rank, name, level, sp, source, learning, binding, "unverified"))
    if not args.rows:
        for group, count in sorted(counts.items()):
            out.writerow((*group, count))


if __name__ == "__main__":
    main()
