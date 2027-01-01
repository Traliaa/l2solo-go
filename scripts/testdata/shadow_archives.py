"""Build private, disposable ZIP inputs for TestShadowWeaponArchive."""
import json
import os
from pathlib import Path
import subprocess
import sys
from zipfile import ZipFile

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS))
from convert_datapack import convert, parse  # noqa: E402


PAGES = "scripts/custom/ShadowWeapons/"
PREFIX = "Living Worlds 0.1.27/dist/game/data/"
D = list(range(8821, 8830))
C = [8937, 8934, 8932, 8928, 8931, 8929, 8926, 8933, 8927, 8930]


def synthetic():
    files = {PAGES + "exchange_no.html": b"<html>No coupons</html>"}
    for i, (name, ids) in enumerate([("d", D), ("c", C), ("both", D + sorted(C))], 1):
        bypass = f'npc_%objectId%_multisell {306893000+i}'
        files[PAGES + f"exchange_{name}.html"] = f'<a action="bypass {bypass}">Trade</a>'.encode()
        rows = "".join(
            f'<item><ingredient id="{8869 if item in D else 8870}" count="1"/>'
            f'<production id="{item}" count="1"/></item>' for item in ids)
        files[f"multisell/{306893000+i}.xml"] = (
            f"<list><npcs><npc>30288</npc></npcs>{rows}</list>").encode()
    for name, ids, grade, minutes in [("08800-08899", D, "D", 90), ("08900-08999", C, "C", 120)]:
        rows = ""
        if grade == "D":
            rows = "".join(f'<item id="{i}" type="EtcItem"><set name="is_stackable" val="true"/></item>'
                           for i in [8869, 8870])
        for item in ids:
            rows += (f'<item id="{item}" type="Weapon"><set name="crystal_type" val="{grade}"/>'
                     f'<set name="duration" val="{minutes}"/><set name="bodypart" val="rhand"/>'
                     '<set name="is_dropable" val="false"/><set name="is_tradable" val="false"/>'
                     '<set name="is_sellable" val="false"/></item>')
        files[f"stats/items/{name}.xml"] = f"<list>{rows}</list>".encode()
    return files


def snapshot(root):
    return {p.relative_to(root).as_posix(): p.read_bytes() for p in root.rglob("*") if p.is_file()}


def invoke(script, archive, target, failure=""):
    result = subprocess.run([sys.executable, "-B", str(SCRIPTS / script), str(archive), str(target)],
                            capture_output=True, timeout=30)
    if bool(result.returncode) != bool(failure) or failure.encode() not in result.stderr:
        raise RuntimeError(f"{script}: unexpected status {result.returncode}: {result.stderr[-500:]!r}")


def stage(root):
    root.mkdir()
    optional = synthetic()
    if src := os.environ.get("TEST_SHADOW_XML"):
        optional = {name: (Path(src) / name).read_bytes() for name in optional}
    common = {"geodata/20_20.l2j": b"terrain marker",
              "stats/players/templates/1stClass/HumanKnight.xml": b"<list/>",
              "html/villagemaster/30288.htm": b"<html>original\r\n</html>",
              "stats/players/skillTrees/1stClass/HumanKnight.xml": b"<list/>"}
    common.update({k: v for k, v in optional.items() if k.startswith("stats/")})
    full = common | optional
    for case, files in [("old", common),
                        ("lists", common | {k: v for k, v in optional.items() if k.startswith("multisell/")}),
                        ("partial", common | {PAGES + "exchange_no.html": optional[PAGES + "exchange_no.html"]}),
                        ("full", full)]:
        archive = root / (case + ".zip")
        target = root / case
        with ZipFile(archive, "x") as z:
            for name, data in files.items():
                z.writestr(PREFIX + name, data)
            for name in (PAGES + "ShadowWeapons.java", PAGES + "exchange_extra.html", "multisell/306893004.xml"):
                z.writestr(PREFIX + name, b"<ignored/>")
        invoke("import-ct0.py", archive, target)
        if snapshot(target) != {"data/" + name: raw for name, raw in files.items()}:
            raise RuntimeError("extraction mismatch: " + case)
    # Refuse replacement, even when upgrading an existing legacy directory.
    before = snapshot(root / "old")
    invoke("import-ct0.py", root / "full.zip", root / "old", "destination must be new")
    if snapshot(root / "old") != before:
        raise RuntimeError("existing files changed")
    duplicate = root / "duplicate.zip"
    with ZipFile(duplicate, "x") as z:
        for name, data in full.items():
            z.writestr(PREFIX + name, data)
        z.writestr("other/dist/game/data/" + PAGES + "exchange_d.html", b"collision")
    invoke("import-ct0.py", duplicate, root / "collision", "FileExistsError")
    invoke("convert_datapack.py", root / "full.zip", root / "unverified", "incomplete Living Worlds")
    if (root / "collision").exists() or (root / "unverified").exists():
        raise RuntimeError("failed import published a destination")

    # Focused reader fixture only. The real converter above must reject
    # this subset, which cannot satisfy the pinned 1754-definition manifest.
    json_root = root / "focused"
    for name, raw in optional.items():
        target = json_root / ("extra" if name.startswith("multisell/") else "data") / name
        target.parent.mkdir(parents=True, exist_ok=True)
        if name.endswith(".xml"):
            target.with_suffix(".xml.json").write_text(json.dumps(convert(parse(raw))), encoding="utf-8")
        else:
            target.write_bytes(raw)
    (json_root / "definitions.json").write_bytes(b"{}")
    # Older JSON packs carried the XML definitions as extras but had no
    # custom/ShadowWeapons pages. A manifest alone must not enable service.
    legacy = root / "legacy_json"
    for path in json_root.rglob("*.json"):
        target = legacy / path.relative_to(json_root)
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(path.read_bytes())


if __name__ == "__main__":
    stage(Path(sys.argv[1]))
