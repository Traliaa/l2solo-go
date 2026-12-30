"""Run the CT0 quests 4 through 18 integration tests on a disposable, socket-only cluster."""
import argparse
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from zipfile import ZipFile

QUEST = "Q00004_LongLiveThePaagrioLord"
DIGEST = "0878fab2eaa04749c2e958dd7a1a0eb82089a9bce878f093829786eb5409527c"


def verify_pages(archive):
    expected = {f"30578-{i:02}.htm" for i in range(7)}
    expected.update(f"{npc}-{i:02}.htm" for npc in (30559, 30560, 30562, 30566, 30585, 30587)
                    for i in (1, 2))
    pages = {}
    prefix = f"/dist/game/data/scripts/quests/{QUEST}/"
    with ZipFile(archive) as source:
        for entry in source.infolist():
            _, sep, name = entry.filename.partition(prefix)
            if not sep or not name.lower().endswith((".htm", ".html")):
                continue
            if name not in expected or name in pages or not 0 < entry.file_size <= 16384:
                raise ValueError("unexpected, duplicate or invalid quest 4 page")
            pages[name] = source.read(entry)
    if expected != pages.keys():
        raise ValueError(f"missing quest 4 pages: {sorted(expected - pages.keys())}")
    digest = hashlib.sha256()
    for name in sorted(pages):
        digest.update(name.encode() + b"\0" + hashlib.sha256(pages[name]).digest())
    if digest.hexdigest() != DIGEST:
        raise ValueError("quest 4 pages differ from the 0.1.27 archive")
    print("Verified 19 quest 4 pages", flush=True)
    return pages


def check(archive, root):
    pages = verify_pages(archive)
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("PG", "CT0_", "TEST_CT0_"))}

    def run(*cmd, **kwargs):
        subprocess.run(cmd, check=True, env=env, **kwargs)

    pack = root / "game"
    run(sys.executable, "scripts/convert_datapack.py", archive, pack)
    folder = pack / "data/scripts/quests" / QUEST
    for name, body in pages.items():
        if (folder / name).read_bytes() != body:
            raise ValueError(f"altered quest 4 page: {name}")
    env["CT0_REQUIRE_JSON"] = "1"
    if os.getenv("CT0_ITEMS_JSON"):
        env["CT0_ITEMS_JSON"] = os.environ["CT0_ITEMS_JSON"]

    db = root / "pg"
    run("initdb", "-D", db, "-A", "trust", "-U", "postgres", "-E", "UTF8",
        "--locale=C", stdout=subprocess.DEVNULL)
    run("pg_ctl", "-D", db, "-l", root / "pg.log", "-o", f"-k {root} -h ''", "-w", "start")
    try:
        dsn = f"host={root} user=postgres dbname=postgres sslmode=disable"
        for path in sorted(Path("migrations").glob("[0-9]*_*.sql")):
            sql = path.read_bytes().split(b"-- +goose Down")[0]
            run("psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-1", "-f", "-", dsn, input=sql)
        env["TEST_CT0_PAAGRIO_STAND"] = str(root)
        env["TEST_CT0_RUNE"] = str(pack)
        env["TEST_CT0_RUNE_FAILURE"] = "1"
        env["TEST_CT0_DELIVERIES"] = str(pack)
        env["TEST_CT0_DELIVERY_FAILURE"] = "1"
        env["TEST_CT0_MEETINGS"] = str(pack)
        env["TEST_CT0_MEETING_FAILURE"] = "1"
        env["TEST_CT0_TRAVEL"] = str(pack)
        env["TEST_CT0_TRAVEL_FAILURE"] = "1"
        env["TEST_CT0_MINERS"] = str(pack)
        env["TEST_QUEST404_DB"] = dsn
        run("go", "test", "-race", "-v", "-count=1", "-run",
            "^(TestPaagrioDialogsPostgres|TestMinersFavorPostgres|TestMinersFavorProsperityPostgres|TestMinersProsperityMaestroPostgres|TestTravelQuestPostgres|TestSecretMeetingPostgres|TestGoddardDeliveryPostgres|TestRuneQuestsPostgres|TestRuneLightAndRamPostgres|TestForestPostgres)$", "./internal/interlude")
    finally:
        run("pg_ctl", "-D", db, "-w", "stop")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="paagrio-") as directory:
        check(args.archive, Path(directory))
