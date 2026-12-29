"""List CT0 quest entry points from the operator's 0.1.27 zip without extracting sources."""
import argparse
import collections
import pathlib
import re
import zipfile


# Track reviewed server paths only. A Java source is not proof of playability.
STATUS = {1: "connected", 2: "connected", 4: "connected", 212: "connected",
          234: "connected", 235: "connected", 241: "connected", 242: "connected",
          246: "connected", 247: "connected", 348: "partial", 373: "connected",
          217: "connected", 226: "connected", 401: "connected", 402: "connected", 403: "connected",
          255: "partial", 999: "partial", 404: "connected", 405: "connected",
          406: "connected", 407: "connected", 408: "connected", 409: "connected",
          410: "connected", 411: "connected", 412: "connected", 413: "connected",
          414: "connected", 415: "connected", 416: "connected", 417: "connected", 418: "connected", 419: "connected", 420: "connected", 421: "connected", 422: "connected", 426: "connected",
          99: "connected", 100: "connected", 216: "connected", 221: "connected",
          225: "connected", 231: "connected", 431: "connected", 432: "connected",
          601: "connected", 602: "connected", 605: "connected", 609: "connected",
          611: "connected", 615: "connected", 624: "connected"}


def inventory(archive):
    quests = {}
    seen_ids = set()
    pages = collections.Counter()
    pattern = re.compile(r"/dist/game/data/scripts/quests/(Q(\d{5})_[^/]+)/([^/]+)$")
    for path in archive.namelist():
        match = pattern.search("/" + path)
        if not match:
            continue
        name, number, file = match.groups()
        if file.endswith(".htm"):
            pages[name] += 1
        if file != name + ".java":
            continue
        if int(number) in seen_ids:
            raise ValueError(f"duplicate entry point {name}")
        seen_ids.add(int(number))
        quests[name] = int(number)
    if not quests:
        raise ValueError("no CT0 quest entry points")
    return [(qid, name, pages[name]) for name, qid in sorted(quests.items())]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=pathlib.Path)
    args = parser.parse_args()
    with zipfile.ZipFile(args.archive) as source:
        rows = inventory(source)
    print("id\tscript\thtml\tstatus")
    for row in rows:
        print(*row, STATUS.get(row[0], "unreviewed"), sep="\t")


if __name__ == "__main__":
    main()
