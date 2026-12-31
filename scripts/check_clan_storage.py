"""Static check only. Run from the repository root with sqlc on PATH."""
import re
import subprocess
from pathlib import Path

subprocess.run(["sqlc", "--no-remote", "diff"], check=True)
storage = Path("internal/storage")
queries = (storage / "query.sql.go").read_text()
models = (storage / "models.go").read_text()
clan = "Leader Name Rank Alliance Imperium Reputation"
for name, model, fields in [
    ("LockClan", "InterludeClan", clan),
    ("LiveClan", "LiveClanRow", clan + " AllyCrestID"),
    ("ClanRoster", "ClanRosterRow",
     "ObjectID Name ClassID Sex Xp Leader ClanName Rank Reputation Alliance AllyName AllyCrestID"),
]:
    definition = (models + queries).split(f"type {model} struct {{", 1)[1].split("\n}", 1)[0]
    method = queries.split(f"func (q *Queries) {name}(", 1)[1].split("\n}", 1)[0]
    columns = re.findall(r"^\s+(\w+)\s", definition, re.M)
    scan = re.findall(r"&i\.(\w+)", method)
    if columns != fields.split() or scan != columns:
        raise SystemExit(f"{name} mismatch: model={columns} scan={scan}")
for name in ("LearnClanImperium", "JoinAlliance", "MPCCRights", "SaveAllianceCrest"):
    if queries.count(f"func (q *Queries) {name}(") != 1:
        raise SystemExit(f"missing or duplicate {name}")
