"""Load only the verified L2J 2.6.2.0 data XML. Connection via libpq environment."""
import csv
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import xml.etree.ElementTree as ET
from collections import Counter

REVISION = "b319c9a4a0a2ce53808306b113e3ee6c834a7f94"
DIGEST = "0e1f63748f060adb88d4b1a24624c61ca0a02983bb94d00ed4577053542e2953"
ROOT = "src/main/resources/data"
KINDS = {
    "stats/items": "items", "stats/npcs": "npcs", "stats/skills": "skills",
    "recipes.xml": "recipes", "stats/chars/classList.xml": "classes",
    "stats/armorsets": "sets", "stats/pets": "pets", "doors.xml": "doors",
    "stats/options": "options", "stats/transformations": "transformations",
}
EXPECTED = Counter(items=19199, npcs=10461, skills=8136, recipes=1000, classes=107,
                   sets=204, pets=52, doors=1301, options=24985, transformations=111)


def record(kind, path, node):
    attrs = dict(node.attrib)
    code = int(attrs.pop("classId" if kind == "classes" else "id"))
    name = attrs.pop("name", "")
    subtype = attrs.pop("type", node.tag)
    for child in node.findall("set"):
        if "name" in child.attrib and "val" in child.attrib:
            attrs[child.get("name")] = child.get("val")
    for child in node.findall("stats/*"):
        for key, value in child.attrib.items():
            attrs[child.tag + "." + key] = value
    node.tail = None
    ET.indent(node)
    return (kind, code, name, subtype, path, json.dumps(attrs, ensure_ascii=False),
            ET.tostring(node, encoding="unicode"))


def prepare(repo, sql):
    counts, digest, files = Counter(), hashlib.sha256(), 0
    sql.write("""BEGIN;
SET LOCAL lock_timeout='5s';
LOCK TABLE hf5_catalog.entries, hf5_catalog.sources IN SHARE ROW EXCLUSIVE MODE;
DELETE FROM hf5_catalog.entries;
DELETE FROM hf5_catalog.sources;
COPY hf5_catalog.sources(path,revision,sha256,content) FROM STDIN WITH (FORMAT csv);
""")
    with tempfile.TemporaryFile(mode="w+", encoding="utf-8") as entries:
        sources = csv.writer(sql, quoting=csv.QUOTE_ALL, lineterminator="\n")
        rows = csv.writer(entries, quoting=csv.QUOTE_ALL, lineterminator="\n")
        with subprocess.Popen(["git", "-C", repo, "archive", REVISION, ROOT],
                              stdout=subprocess.PIPE) as proc:
            try:
                with tarfile.open(fileobj=proc.stdout, mode="r|") as archive:
                    for m in archive:
                        if not m.name.endswith(".xml") or "/custom/" in m.name:
                            continue
                        if not m.isfile() or m.size > 16 << 20:
                            raise ValueError(m.name)
                        path = m.name.removeprefix(ROOT + "/")
                        raw = archive.extractfile(m).read()
                        checksum = hashlib.sha256(raw)
                        digest.update(m.name.encode() + b"\0" + checksum.digest())
                        if b"<!DOCTYPE" in raw or b"<!ENTITY" in raw:
                            raise ValueError(path)
                        root = ET.fromstring(raw)
                        files += 1
                        sources.writerow([path, REVISION, checksum.hexdigest(), r"\x" + raw.hex()])
                        kind = KINDS.get(path) or KINDS.get(str(Path(path).parent))
                        if kind:
                            for node in root:
                                rows.writerow(record(kind, path, node))
                                counts[kind] += 1
            except tarfile.TarError as err:
                raise RuntimeError("Cannot read the pinned High Five revision") from err
            finally:
                proc.stdout.close()
            if proc.wait():
                raise RuntimeError("git archive failed")
        if digest.hexdigest() != DIGEST or counts != EXPECTED or files != 2091:
            raise ValueError((files, counts, digest.hexdigest()))
        sql.write("\\.\nCOPY hf5_catalog.entries(kind,code,name,subtype,source,properties,definition) FROM STDIN WITH (FORMAT csv);\n")
        entries.seek(0)
        for line in entries:
            sql.write(line)
    sql.write("\\.\nANALYZE hf5_catalog.entries;\nCOMMIT;\n")
    return files, counts


if __name__ == "__main__":
    if len(sys.argv) != 2 or not os.getenv("PGDATABASE"):
        sys.exit("Set PGDATABASE and run python3 scripts/import_hf5.py /path/to/l2j-server-datapack")
    with tempfile.TemporaryFile(mode="w+", encoding="utf-8") as sql:
        result = prepare(sys.argv[1], sql)
        sql.seek(0)
        subprocess.run(["psql", "-X", "-v", "ON_ERROR_STOP=1"], stdin=sql,
                       env={**os.environ, "PGCLIENTENCODING": "UTF8"}, check=True)
        print(result)
