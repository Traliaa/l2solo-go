"""Run only the CT0 town and Four Sepulchers resource checks from the repository root."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

import convert_datapack

sys.path.insert(0, "docs/ct0-0.1.27")
import reference


EXTRA = {
    "Routes.xml", "Doors.xml", "zones/custom_script.xml", "zones/effect.xml",
    "scripts/ai/areas/ImperialTomb/FourSepulchers/FourSepulchers.xml",
}


def fixtures(dest):
    names = EXTRA.copy()
    for kind, starts in [("npcs", [18100, 18200, 25300, 31400]),
                         ("items", [0, 100, 3900, 5100, 5700, 6700, 7200])]:
        names.update(f"stats/{kind}/{first:05}-{first + 99:05}.xml" for first in starts)
    entries = {path: (group, digest) for path, group, digest in reference.catalog()
               if path.removeprefix("dist/game/data/") in names
               or ("Q00620_FourGoblets/" in path and path.endswith(".htm"))
               or ("/FourSepulchers/" in path and path.endswith(".html"))}
    for path, raw in reference.read_files(entries):
        name = path.removeprefix("dist/game/data/")
        for fmt in ("xml", "json"):
            directory = "extra" if fmt == "json" and name in EXTRA else "data"
            file = dest / fmt / directory / name
            file.parent.mkdir(parents=True, exist_ok=True)
            if fmt == "json" and name.endswith(".xml"):
                obj = convert_datapack.convert(convert_datapack.parse(raw))
                file.with_suffix(".xml.json").write_text(json.dumps(obj), encoding="utf-8")
            else:
                file.write_bytes(raw)
    # Select the JSON reader in this temporary fixture. This is not a full manifest.
    (dest / "json/definitions.json").write_text("{}", encoding="utf-8")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as root:
        fixtures(Path(root))
        subprocess.run(["go", "test", "-p", "1", "-count=1", "-v",
                        "-run", "^TestArchivePackPaths$", "./internal/interlude"],
                       env=dict(os.environ, TEST_ARCHIVE_PACK=root), check=True)
