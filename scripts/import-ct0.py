"""Extract CT0 character, skill, item, NPC and spawn XML plus server terrain to a new directory."""
import argparse
from pathlib import Path
import re
import shutil
import tempfile
from zipfile import ZipFile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("archive", type=Path)
parser.add_argument("destination", type=Path)
args = parser.parse_args()
target = args.destination.absolute()
if target.exists() or target.is_symlink():
    parser.error("destination must be new")
allowed = re.compile(
    r"(?:[\w .-]+/)*dist/game/(data/(?:"
    r"html/(?:noquest|alreadycompleted)\.htm|scripts/quests/(?:Q00001_LettersOfLove|Q00002_WhatWomenWant)/\d{5}-\d{2}\.htm|"
    r"SkillLearn\.xml|MerchantPriceConfig\.xml|zones/(?:custom_town|water|custom_water)\.xml|buylists/\d+\.xml|teleporters/town/\d+\.xml|html/teleporter/teleports\.htm|html/trainer/\d+-noteach\.htm|"
    r"scripts/quests/(?:Q00999_T0Tutorial/\d{5}-\d{2}a?|Q00255_Tutorial/tutorial_(?:09|11|15))\.htm|"
    r"scripts/village_master/(?:ElfHumanFighterChange1/(?:30066|30288|30373|32094)-(?:01|0[5-7]|2[5-8])|ElfHumanFighterChange2/30109-(?:09|1[0-2]|4[89]|5[01]))\.htm|"
    r"html/(?:default|teleporter|merchant|warehouse|trainer|villagemaster|guard)/[0-9]+(?:-[0-9]+)?\.htm|"
    r"mapregion/[\w.-]+\.xml|zones/respawn\.xml|geodata/\d{2}_\d{2}\.l2j|spawns/(?:[\w -]+/)*[\w .-]+\.xml|"
    r"stats/(?:hitConditionBonus\.xml|statBonus\.xml|(?:skills|items|npcs)/\d{5}-\d{5}\.xml|"
    r"players/(?:experience\.xml|initialEquipment\.xml|skillTrees/1stClass/(?:HumanWizard|HumanKnight)\.xml|skillTrees/2ndClass/Paladin\.xml|skillTrees/StartingClass/\w+\.xml|"
    r"templates/(?:\w+/)*\w+\.xml))))"
)
with ZipFile(args.archive) as source, tempfile.TemporaryDirectory(dir=target.parent) as tmp:
    root = Path(tmp) / "game"
    size = 0
    for entry in source.infolist():
        match = allowed.fullmatch(entry.filename)
        if not match:
            continue
        name = match[1]
        size += entry.file_size
        if entry.file_size > (128 << 20) or size > (2 << 30):
            parser.error("data exceeds extraction limits")
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with source.open(entry) as src, path.open("xb") as dst:
            shutil.copyfileobj(src, dst)
    if not any(root.rglob("*.l2j")) or not any(root.rglob("templates/**/*.xml")):
        parser.error("server terrain or class templates missing")
    root.rename(target)
    print(target, size, "bytes")
