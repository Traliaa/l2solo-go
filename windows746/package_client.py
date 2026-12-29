"""Build a signed update and an optional full ZIP from approved local inputs."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
CLIENTS = {"Interlude": "Interlude-C6.zip", "HighFive": "HighFive-5.zip"}
OPENSSL = os.getenv("OPENSSL", "openssl")
KEY = Path.home()/".config/l2solo/portal-patch.pem"


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def files(root):
    paths = {}
    seen = set()
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise ValueError(f"symlink: {path}")
        if path.is_dir():
            continue
        parts = path.relative_to(root).parts
        name = "/".join((parts[0].lower(), *parts[1:]))
        if any(part.endswith((" ", ".")) for part in parts):
            raise ValueError(name)
        if not path.is_file() or name.lower() in seen or any(c in name for c in '\\:<>"|?*'):
            raise ValueError(name)
        seen.add(name.lower())
        paths[name] = path
    return paths


def package(edition, client, patch, markers, output, full, default_user=None):
    if default_user is not None and (not full or default_user.is_symlink() or
            not default_user.is_file() or not 0 < default_user.stat().st_size <= 1 << 20):
        raise ValueError("use a reviewed default user.ini for a full bundle only")
    if not client.is_dir() or not patch.is_dir() or client.is_symlink() or patch.is_symlink():
        raise ValueError("use real directories")
    if client.resolve().is_relative_to(patch.resolve()) or patch.resolve().is_relative_to(client.resolve()):
        raise ValueError("client and patch must be separate")
    if any(output.resolve().is_relative_to(p.resolve()) for p in (patch, client)):
        raise ValueError("output must be separate")
    pub = subprocess.check_output([OPENSSL, "pkey", "-in", KEY, "-pubout", "-outform", "DER"])[-32:]
    if f'const releaseKey = "{pub.hex()}"' not in (HERE/"bootstrap/update.go").read_text():
        raise ValueError("wrong release key")
    base, changes = files(client), files(patch)
    if not {"system/l2.ini", "system/L2.exe"} <= set(changes):
        raise ValueError("provide a reviewed system/L2.exe and system/l2.ini in patch")
    for name in changes:
        if (len(name.split("/")) != 2 or name.split("/")[0] not in {"system", "systextures"}
                or name.lower() in {"system/option.ini", "system/user.ini", "system/autologin.ini"}
                or not changes[name].stat().st_size):
            raise ValueError(name)
    if len(set(markers)) < 2 or any(m not in base or len(m.split("/")) != 2 or
                                    m.split("/")[0] not in {"maps", "animations", "textures"} for m in markers):
        raise ValueError("supply at least two unmodified data files as markers")
    if len(changes)>4096 or sum(p.stat().st_size for p in changes.values()) > 1<<30:
        raise ValueError("patch too large")
    output.mkdir(parents=True, exist_ok=False)
    archive = output/f"Patch-{edition}.zip"
    with zipfile.ZipFile(archive, "x", zipfile.ZIP_DEFLATED) as z:
        for name, path in changes.items():
            z.write(path, name)
    if archive.stat().st_size > 512<<20:
        raise ValueError("compressed patch too large")
    manifest = dict(Edition=edition, Archive=digest(archive),
                    Files={n:digest(p) for n,p in changes.items()},
                    Markers={m:digest(base[m]) for m in markers})
    body = json.dumps(manifest, sort_keys=True).encode()
    with tempfile.NamedTemporaryFile() as temp:
        temp.write(body)
        temp.flush()
        sig = subprocess.check_output([OPENSSL, "pkeyutl", "-sign", "-rawin", "-inkey", KEY, "-in", temp.name])
    archive.with_suffix(".json").write_text(json.dumps({k:base64.b64encode(v).decode() for k,v in
                                                        [("Body",body),("Signature",sig)]}))
    name = "Solo-"+edition
    launcher = HERE/"releases"/(name+".zip")
    if full:
        bundle = output/CLIENTS[edition]
        dirs = {"maps","textures","systextures","animations","staticmeshes","sounds","music","voice","forcefeedback"}
        changed = {k.lower() for k in changes}
        resources = {n:p for n,p in base.items() if n.split("/")[0] in dirs and n.lower() not in changed}
        for required in ("maps","animations","textures","staticmeshes","systextures","sounds"):
            if not any(n.startswith(required+"/") for n in resources):
                raise ValueError("missing "+required)
        with zipfile.ZipFile(launcher) as src, zipfile.ZipFile(bundle,"x",zipfile.ZIP_DEFLATED,compresslevel=2) as z:
            z.writestr(name+".exe",src.read(name+".exe"))
            z.writestr("README.txt",src.read("README.txt"))
            z.writestr("system/Option.ini",b"[Video]\r\nGamePlayViewportX=1280\r\nGamePlayViewportY=800\r\nStartupFullScreen=False\r\n")
            if default_user is not None:
                z.write(default_user, "system/user.ini")
            for n,p in (resources|changes).items():
                if n in resources and p.suffix.lower() not in {".unr",".utx",".ukx",".uax",".usx",".ogg",".ifr",".usk",".bmp",".uix",".ugx"}:
                    raise ValueError("unexpected resource "+n)
                z.write(p,n)
        if bundle.stat().st_size > 20<<30:
            raise ValueError("full ZIP too large")
        with zipfile.ZipFile(bundle) as z:
            if sum(i.file_size for i in z.infolist()) > 40<<30 or z.testzip():
                raise ValueError("failed bundle check")
        print(bundle.name,digest(bundle))
    print(archive.name,manifest["Archive"])


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("edition",choices=CLIENTS)
    for arg in ("client","patch","output"):
        p.add_argument(arg,type=Path)
    p.add_argument("--marker",action="append",required=True)
    p.add_argument("--full",action="store_true")
    p.add_argument("--default-user", type=Path, help="reviewed stock user.ini for new installations only")
    args = p.parse_args()
    package(args.edition, args.client, args.patch, args.marker, args.output, args.full, args.default_user)
