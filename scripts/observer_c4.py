"""Generate the private C4 comparison index from the supplied L2Solo archive."""
import json
import sys
import tarfile


def index(src):
    with tarfile.open(src, 'r:gz') as archive:
        entry = archive.getmember('L2Solo/data/KnowledgeBase/items.json')
        if not entry.isfile() or entry.size > 32 << 20:
            raise ValueError('invalid item catalog')
        codes = sorted(row['id'] for row in json.load(archive.extractfile(entry)))
        if not codes or any(type(i) is not int or i <= 0 for i in codes) or len(set(codes)) != len(codes):
            raise ValueError('invalid item IDs')
        return codes


if __name__ == '__main__':
    print(json.dumps(index(sys.argv[1]), separators=(',', ':')))
