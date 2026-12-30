"""Read the CT0 reference from this checkout. Only unpack writes files."""
import argparse
import hashlib
import lzma
from pathlib import Path, PurePosixPath
import sys
import tarfile
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parent


def checked(name):
    for line in (ROOT / "SHA256SUMS").read_text(encoding="utf-8").splitlines():
        digest, filename = line.split("  ", 1)
        if name == filename:
            src = ROOT / filename
            if hashlib.sha256(src.read_bytes()).hexdigest() != digest:
                raise ValueError(f"Checksum mismatch: {filename}")
            return src
    raise ValueError(f"Missing checksum: {name}")


def catalog():
    with lzma.open(checked("files.tsv.xz"), "rt", encoding="utf-8") as src:
        next(src)
        for line in src:
            path, archive, digest = line.rstrip("\n").split("\t")
            yield path, archive, digest


def read_files(entries, dest=None):
    total = 0
    for group in sorted({group for group, _ in entries.values()}):
        name = group + ".tar.xz"
        with tarfile.open(checked(name), "r|xz") as bundle:
            for member in bundle:
                if member.name not in entries:
                    continue
                path = PurePosixPath(member.name)
                owner, digest = entries[member.name]
                if (owner != group or not member.isfile() or path.is_absolute()
                        or ".." in path.parts or "\\" in member.name or ":" in member.name):
                    raise ValueError(f"Unexpected member: {member.name}")
                data = bundle.extractfile(member).read()
                if hashlib.sha256(data).hexdigest() != digest:
                    raise ValueError(f"Checksum mismatch: {member.name}")
                if dest is not None:
                    target = dest / path
                    target.parent.mkdir(parents=True, exist_ok=True)
                    with target.open("xb") as out:
                        out.write(data)
                total += 1
                yield member.name, data
    if total != len(entries):
        raise ValueError(f"Expected {len(entries)} files, read {total}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    for action in ("quest", "skill"):
        commands.add_parser(action).add_argument("id", type=int)
    commands.add_parser("find").add_argument("substring")
    commands.add_parser("cat").add_argument("path")
    commands.add_parser("verify")
    unpack = commands.add_parser("unpack")
    unpack.add_argument("directory", type=Path)
    unpack.add_argument("groups", nargs="*")
    args = parser.parse_args()
    action = args.action
    if action == "find":
        for path, group, _ in catalog():
            if args.substring.casefold() in path.casefold():
                print(group, path, sep="\t")
        return
    if action in ("quest", "skill", "cat"):
        if action == "cat":
            wanted = args.path
        else:
            index = checked(action + "s.tsv").read_text(encoding="utf-8")
            paths = [line.split("\t")[-1] for line in index.splitlines()[1:]
                     if line.split("\t")[0] == str(args.id)]
            if len(paths) != 1:
                parser.error(f"Unknown or ambiguous {action} ID: {args.id}")
            wanted = paths[0]
        entries = {p: (g, h) for p, g, h in catalog() if p == wanted}
        if not entries:
            parser.error(f"Unknown path: {wanted}")
        (_, data), = read_files(entries)
        if action == "skill":
            node = ET.fromstring(data).find(f"skill[@id='{args.id}']")
            if node is None:
                parser.error("ID missing in source XML")
            data = ET.tostring(node, encoding="utf-8")
        sys.stdout.buffer.write(data)
        return
    groups = set(getattr(args, "groups", []))
    entries = {p: (g, h) for p, g, h in catalog() if not groups or g in groups}
    unknown = groups - {g for g, _ in entries.values()}
    if unknown:
        parser.error(f"Unknown groups: {sorted(unknown)}")
    dest = None
    if action == "unpack":
        dest = args.directory
        if dest.exists():
            parser.error("Choose a new directory; existing paths are never overwritten")
        dest.mkdir(parents=True)
    else:
        for name in ("quests.tsv", "skills.tsv", "LICENSE"):
            checked(name)
    for _ in read_files(entries, dest):
        pass
    print(f"Verified {len(entries)} files")


if __name__ == "__main__":
    main()
