"""Measure return ticks, then count searches separately using Go atomic coverage."""
from pathlib import Path
import re
import subprocess
import tempfile


PACKAGE = Path("internal/interlude")
TEST = "^TestMonsterReturnLoad$"


def run(pattern, *options):
    subprocess.run(["go", "test", "-timeout=45s", "-run", pattern,
                    *options, "./" + str(PACKAGE)], check=True)


def entries(profile):
    # Go's entry block starts on the method declaration line. Fail closed if
    # either the signatures or the profile format no longer match.
    methods = {"respond", "monsterHomePath", "nearestHomeTurns", "findPath", "searchNodes"}
    locations = {}
    for filename in ("monster.go", "pathfinding.go"):
        for number, line in enumerate((PACKAGE / filename).read_text().splitlines(), 1):
            match = re.match(r"func \(\w+ \*\w+\) (\w+)\(", line)
            if match and match[1] in methods:
                locations[filename, number] = match[1]
    result = {}
    for line in profile.read_text().splitlines():
        match = re.search(r"/internal/interlude/(\w+\.go):(\d+)\.\d+,\d+\.\d+ \d+ (\d+)$", line)
        if match:
            name = locations.get((match[1], int(match[2])))
            if name:
                if name in result:
                    raise ValueError(f"ambiguous coverage for {name}")
                result[name] = int(match[3])
    if result.keys() != methods:
        raise ValueError(f"missing coverage for {methods - result.keys()}")
    return result


def main():
    run(TEST, "-v", "-count=5")
    run(TEST, "-race", "-count=1")
    with tempfile.TemporaryDirectory() as tmp:
        for count in (1, 8):
            profile = Path(tmp) / "return.cover"
            run(f"{TEST}/^observers{count}$", "-count=1", "-covermode=atomic",
                f"-coverprofile={profile}")
            calls = entries(profile)
            print(f"observers={count}", calls, flush=True)
            expected = dict(respond=201 * 24 * count, monsterHomePath=24,
                            nearestHomeTurns=8, findPath=48, searchNodes=24)
            if calls != expected:
                raise ValueError(f"unexpected call counts for {count} observers")


if __name__ == "__main__":
    main()
