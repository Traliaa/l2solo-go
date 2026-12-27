"""Root-installed controller. Repository builds run as a separate user."""
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import socket
import struct
import subprocess as sp
import sys
import tarfile
import tempfile
import time
from urllib.request import urlopen

REPO = "Traliaa/l2solo-go"
WORKFLOW = 468938853
BASE = Path("/opt/solo-deploy")
CONF = Path("/etc/solo-update")
REL = BASE / "releases"
LIVE = REL / "current"
PENDING = REL / "pending"
BACKUPS = Path("/var/backups/solo-update")
UNITS = ("l2login", "l2panel-web", "l2solo")


def api(path):
    with urlopen(f"https://api.github.com/repos/{REPO}/{path}", timeout=15) as response:
        return json.load(response)


def approved(run):
    return (run["workflow_id"] == WORKFLOW and run["path"] == ".github/workflows/check.yml"
            and run["head_repository"]["full_name"] == REPO
            and run["event"] == "push" and run["head_branch"] == "main"
            and run["status"] == "completed" and run["conclusion"] == "success"
            and bool(re.fullmatch("[a-f0-9]{40}", run["head_sha"])))


def latest():
    runs = api(f"actions/workflows/{WORKFLOW}/runs?branch=main&event=push&per_page=1")["workflow_runs"]
    if runs and approved(runs[0]):
        return runs[0]


def digest(run):
    jobs = api(f"actions/runs/{int(run['id'])}/jobs")["jobs"]
    matches = [j["name"][7:] for j in jobs if j["conclusion"] == "success"
               and j["head_sha"] == run["head_sha"] and re.fullmatch("deploy-[a-f0-9]{64}", j["name"])]
    if len(matches) != 1:
        raise RuntimeError("Missing or ambiguous deployment approval")
    return matches[0]


def schema(root):
    h = hashlib.sha256()
    for path in sorted((root / "migrations").glob("*.sql")) + [root / "scripts/import-ct0.py"]:
        h.update(path.name.encode() + b"\0" + hashlib.sha256(path.read_bytes()).digest())
    return h.hexdigest()


def build(sha, pinned):
    if os.getuid() == 0 or not re.fullmatch("[a-f0-9]{40}", sha):
        raise RuntimeError("Unsafe build context")
    with tempfile.TemporaryDirectory(dir=Path.home()) as tmp:
        with urlopen(f"https://codeload.github.com/{REPO}/tar.gz/{sha}", timeout=60) as response:
            with tarfile.open(fileobj=response, mode="r|gz") as archive:
                total = 0
                for item in archive:
                    total += item.size
                    if total > 128 << 20 or not (item.isdir() or item.isfile()):
                        raise RuntimeError("Unexpected archive entry")
                    archive.extract(item, tmp, filter="data")
        src = Path(tmp) / ("l2solo-go-" + sha)
        if schema(src) != pinned:
            raise RuntimeError("Migrations or importer changed, review before deployment")
        for args in (["npm", "ci", "--prefer-offline", "--no-audit", "--no-fund", "--ignore-scripts"],
                     ["npm", "run", "build"]):
            sp.run(args, cwd=src / "web", stdout=sys.stderr, check=True, timeout=240)
        output = Path(tmp) / "server"
        sp.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                "-ldflags=-s -w", "-o", output, "./cmd/l2solo"], cwd=src,
               check=True, timeout=600, stdout=sys.stderr)
        with output.open("rb") as f:
            shutil.copyfileobj(f, sys.stdout.buffer)


def stage(sha, expected):
    target = REL / sha
    target.mkdir(exist_ok=True, mode=0o755)
    target.chmod(0o755)
    with (target / "candidate").open("wb") as out:
        sp.run(["runuser", "-u", "solo-build", "--", "env", "-i", "HOME=/var/cache/solo-build",
                f"PATH={BASE}/go/bin:{BASE}/node/bin:/usr/bin:/bin", "GOTOOLCHAIN=local",
                f"GOPROXY=file://{BASE}/goproxy,https://proxy.golang.org", "CGO_ENABLED=0",
                "GOMAXPROCS=2", "GOMEMLIMIT=430MiB", "/usr/bin/python3", "-I", __file__,
                "--build", sha, (CONF / "schema").read_text().strip()], check=True, stdout=out)
    path = target / "candidate"
    actual = hashlib.sha256(path.read_bytes()).hexdigest()
    if actual != expected:
        path.unlink()
        raise RuntimeError(f"Digest mismatch {actual} vs {expected}")
    path.chmod(0o755)
    for unit in UNITS:
        dest = target / unit
        dest.unlink(missing_ok=True)
        os.link(path, dest)
    path.unlink()


def busy():
    return bool(sp.check_output(["ss", "-Htn", "state", "established",
                                 "( sport = :7777 or sport = :2106 )"]).strip())


def handshake(port, data):
    if port == 2106:
        return len(data) == 4 and data[:2] == struct.pack("<H", 194)
    return port == 7777 and data == struct.pack("<HBB", 25, 0, 1)


def healthy():
    host = (CONF / "address").read_text().strip()
    for unit in UNITS:
        pid = int(sp.check_output(["systemctl", "show", "-p", "MainPID", "--value", unit]))
        if not pid or not os.path.samefile(f"/proc/{pid}/exe", LIVE / unit):
            return False
    for addr in [host + ":8089", "127.0.0.1:8088"]:
        with urlopen(f"http://{addr}/readyz", timeout=2) as res:
            if res.status != 204:
                return False
    with urlopen(f"http://{host}:8090/", timeout=2) as res:
        if b"ONLINE" not in res.read(512):
            return False
    for port in (2106, 7777):
        with socket.create_connection((host, port), timeout=2) as sock:
            if port == 7777:
                sock.sendall(struct.pack("<HBI", 7, 0, 746))
            data = sock.recv(4, socket.MSG_WAITALL)
            if not handshake(port, data):
                return False
    return True


def switch(name):
    tmp = REL / ".next"
    tmp.unlink(missing_ok=True)
    tmp.symlink_to(name)
    tmp.replace(LIVE)
    sp.run(["systemctl", "restart", *UNITS], check=True)
    for _ in range(40):
        time.sleep(2)
        try:
            if healthy():
                time.sleep(3)
                if healthy():
                    return
        except (OSError, ValueError):
            pass
    raise RuntimeError("Readiness failed")


def rollback():
    old, failed = PENDING.read_text().split()
    print("Restoring", old, flush=True)
    (REL / "failed").write_text(failed)
    switch(old)
    PENDING.unlink()


def activate(sha):
    tmp = REL / ".pending"
    tmp.write_text(f"{os.readlink(LIVE)} {sha}")
    tmp.replace(PENDING)
    try:
        switch(sha)
    except Exception:
        rollback()
        raise
    PENDING.unlink()
    print("Installed", sha, flush=True)


def main():
    if PENDING.exists():
        rollback()
        return
    run = latest()
    if not run:
        return
    sha = run["head_sha"]
    failed = REL / "failed"
    if sha == os.readlink(LIVE) or (failed.exists() and sha == failed.read_text()) or busy():
        return
    if api("commits/main")["sha"] != sha:
        return
    expected = digest(run)
    print("Building", sha, expected, flush=True)
    stage(sha, expected)
    backup = BACKUPS / (sha + ".dump")
    with backup.open("wb") as f:
        sp.run([CONF / "backup"], stdout=f, check=True, timeout=120)
    sp.run(["pg_restore", "-l", backup], stdout=sp.DEVNULL, check=True)
    final = latest()
    if (final and final["id"] == run["id"] and final["run_attempt"] == run["run_attempt"]
            and api("commits/main")["sha"] == sha and (CONF / "enable").exists() and not busy()):
        old = os.readlink(LIVE)
        activate(sha)
        for directory in REL.iterdir():
            if re.fullmatch("[a-f0-9]{40}", directory.name) and directory.name not in (sha, old):
                shutil.rmtree(directory)
        for path in sorted(BACKUPS.glob("*.dump"), key=lambda p: p.stat().st_mtime)[:-7]:
            if re.fullmatch(r"[a-f0-9]{40}\.dump", path.name):
                path.unlink()


if __name__ == "__main__":
    if sys.argv[1:2] == ["--build"]:
        build(*sys.argv[2:])
    else:
        main()
