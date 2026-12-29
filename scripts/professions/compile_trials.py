"""Extract private trial rules from a local 0.1.27 tree. Requires javalang 0.13.0."""

import json
import re
import sys
import zipfile
from pathlib import Path
import javalang as java
from javalang import tree as T

IDS = [q for q in range(211, 234) if q not in (216, 221, 231)]
CLASSES = dict(
    WARRIOR=1,
    KNIGHT=4,
    ROGUE=7,
    WIZARD=11,
    CLERIC=15,
    ELVEN_KNIGHT=19,
    ELVEN_SCOUT=22,
    ELVEN_WIZARD=26,
    ORACLE=29,
    PALUS_KNIGHT=32,
    ASSASSIN=35,
    DARK_WIZARD=39,
    SHILLIEN_ORACLE=42,
    ORC_RAIDER=45,
    ORC_MONK=47,
    ORC_SHAMAN=50,
    SCAVENGER=54,
)


def op(name, *args):
    return {"op": name, "args": args}


def compile_trial(path, rewards):
    tree = java.parse.parse(path.read_text()).types[0]
    const = {
        "ADENA": 57,
        "State.CREATED": 0,
        "State.STARTED": 1,
        "State.COMPLETED": 2,
        "Race.HUMAN": 0,
        "Race.ELF": 1,
        "Race.DARK_ELF": 2,
        "Race.ORC": 3,
    }
    const.update({"PlayerClass." + k: v for k, v in CLASSES.items()})
    for field in tree.fields:
        for var in field.declarators:
            if (
                isinstance(var.initializer, T.Literal)
                and var.initializer.value.isdigit()
            ):
                const[var.name] = int(var.initializer.value, 0)

    # Explicit CT0 correction. Only the Leto switch arm checks item 3292
    # twice but awards item 3291. Preserve the separate road scavenger drop.
    if tree.name == "Q00223_TestOfTheChampion":
        changed = 0
        for _, case in tree.filter(T.SwitchStatementCase):
            if "LETO_LIZARDMAN_OVERLORD" not in case.case:
                continue
            calls = [c for _, c in case.filter(T.MethodInvocation)]
            checks = [
                c
                for c in calls
                if c.member == "getQuestItemsCount"
                and c.arguments[1].member == "LETO_LIZARDMAN_FANG"
            ]
            if len(checks) != 2 or const["LETO_LIZARDMAN_FANG"] != 3292:
                raise ValueError("unexpected Leto checks")
            for c in calls:
                if (
                    c.member == "giveItems"
                    and c.arguments[1].member == "ROAD_RATMAN_HEAD"
                ):
                    c.arguments[1].member = "LETO_LIZARDMAN_FANG"
                    changed += 1
        if changed != 1:
            raise ValueError("unexpected Q223 drop")

    def value(v):
        if isinstance(v, T.MemberReference):
            return const[v.member]
        return int(v.value)

    def convert(n):
        if isinstance(n, str):
            return op("n:" + str(const[n]))
        if n is None:
            return op("null")
        if isinstance(n, list):
            return op("block", *map(convert, n))
        if isinstance(n, T.BlockStatement):
            return convert(n.statements)
        if isinstance(n, T.StatementExpression):
            return convert(n.expression)
        if isinstance(n, T.LocalVariableDeclaration):
            return op(
                "block",
                *(op("let:" + d.name, convert(d.initializer)) for d in n.declarators),
            )
        if isinstance(n, T.Assignment):
            if n.type != "=":
                raise ValueError(n.type)
            return op("let:" + n.expressionl.member, convert(n.value))
        if isinstance(n, T.ReturnStatement):
            return op("return", convert(n.expression))
        if isinstance(n, T.IfStatement):
            return op(
                "if",
                convert(n.condition),
                convert(n.then_statement),
                convert(n.else_statement),
            )
        if isinstance(n, T.TernaryExpression):
            return op(
                "if", convert(n.condition), convert(n.if_true), convert(n.if_false)
            )
        if isinstance(n, T.SwitchStatement):
            cases = []
            for case in n.cases:
                cases.append(
                    op("case", convert(case.statements), *map(convert, case.case))
                )
            return op("switch", convert(n.expression), *cases)
        if isinstance(n, T.BreakStatement):
            return op("break")
        if isinstance(n, T.ForStatement):
            c = n.control
            if isinstance(c, T.EnhancedForControl):
                return op(
                    "each:" + c.var.declarators[0].name,
                    convert(c.iterable),
                    convert(n.body),
                )
            d = c.init.declarators[0]
            return op(
                "loop",
                op("let:" + d.name, convert(d.initializer)),
                convert(c.condition),
                convert(n.body),
                convert(c.update),
            )
        if isinstance(n, T.BinaryOperation):
            result = op(n.operator, convert(n.operandl), convert(n.operandr))
            # javalang attaches the negation of the attackable killer guard
            # to the binary node itself.
            if n.operator == "instanceof":
                for prefix in reversed(n.prefix_operators or []):
                    result = op("unary:" + prefix, result)
            return result
        if isinstance(n, T.ClassCreator):
            return op("new:" + n.type.name, *map(convert, n.arguments))
        if isinstance(n, T.ReferenceType):
            return op("type:" + n.name)
        if isinstance(n, T.Literal):
            if n.value in ["true", "false", "null"]:
                result = op(n.value)
            elif n.value.startswith('"'):
                result = op("s:" + json.loads(n.value))
            else:
                result = op("n:" + n.value)
        elif isinstance(n, T.MemberReference):
            name = (n.qualifier + "." if n.qualifier else "") + n.member
            result = op("n:" + str(const[name])) if name in const else op("var:" + name)
            if n.postfix_operators:
                if n.postfix_operators != ["++"]:
                    raise ValueError(n.postfix_operators)
                result = op("let:" + name, op("+", result, op("n:1")))
        elif isinstance(n, T.MethodInvocation):
            name = (n.qualifier + "." if n.qualifier else "") + n.member
            result = op("call:" + name, *map(convert, n.arguments))
        else:
            raise ValueError(n)
        for sel in n.selectors or []:
            if isinstance(sel, T.ArraySelector):
                result = op("index", result, convert(sel.index))
            else:
                result = op("chain:" + sel.member, result, *map(convert, sel.arguments))
        for prefix in reversed(n.prefix_operators or []):
            result = op("unary:" + prefix, result)
        return result

    data = {
        "script": tree.name,
        "rewards": rewards,
        "events": {},
        "tables": {},
        "chances": {},
    }
    for _, call in tree.constructors[0].filter(T.MethodInvocation):
        if call.member.startswith("add") or call.member == "registerQuestItems":
            data[call.member] = [value(v) for v in call.arguments]
    for _, call in tree.filter(T.MethodInvocation):
        if call.member in ("addSpawn", "checkSpawn"):
            first = call.arguments[0]
            if isinstance(first, T.Literal) or first.member in const:
                data.setdefault("summons", []).append(value(first))
        if call.qualifier == "CHANCES" and call.member == "put":
            key, chance = map(value, call.arguments)
            data["chances"][key] = chance
    for field in tree.fields:
        d = field.declarators[0]
        if d.name == "TALINS_PIECES":
            data["tables"][d.name] = [[value(i) for i in d.initializer.initializers]]
        if d.name == "LARA_LISTS":
            data["tables"][d.name] = [
                [value(i) for i in row.initializers]
                for row in d.initializer.initializer.initializers
            ]
    for method in tree.methods:
        if method.name.startswith("on"):
            data["events"][method.name] = convert(method.body)
    return data


def prepare(patch, out):
    # Only the supported scripts. Paths are constructed from validated names.
    src = out / "classes"
    src.mkdir(parents=True)
    quest = out / "Quest.java"
    with zipfile.ZipFile(patch) as archive:
        for name in archive.namelist():
            if name.endswith("/model/script/Quest.java"):
                dest = quest
            elif name.endswith("/ai/areas/BeastFarm/Tunatun/31537.html"):
                dest = out / "631" / "31537.html"
            else:
                hit = re.search(
                    r"/game/data/scripts/(quests|village_master)/([A-Za-z0-9_]+)/([A-Za-z0-9_-]+\.(?:html?|java))$",
                    name,
                )
                if not hit:
                    continue
                group, script, filename = hit.groups()
                if group == "quests":
                    match = re.match(r"Q(\d{5})_", script)
                    if not match:
                        continue
                    ident = int(match[1])
                    if ident not in IDS and ident != 631 and not 70 <= ident <= 98:
                        continue
                    if ident == 631 and filename.endswith(".java"):
                        continue
                    if filename == script + ".java":
                        dest = src / filename
                    elif filename.endswith(".htm"):
                        dest = (
                            out / "sagas" / script if ident < 100 else out / str(ident)
                        ) / filename
                    else:
                        continue
                elif script in {
                    "ElfHumanClericChange2",
                    "ElfHumanFighterChange2",
                    "ElfHumanWizardChange2",
                    "DarkElfChange2",
                    "OrcChange2",
                } and filename.endswith((".htm", ".html")):
                    dest = out / script / filename
                else:
                    continue
            if archive.getinfo(name).file_size > 2000000:
                raise ValueError(name)
            dest.parent.mkdir(parents=True, exist_ok=True)
            with dest.open("xb") as f:
                f.write(archive.read(name))
    rewards = {}
    for name, key, num in re.findall(
        r"(DF_REWARD_\d+)\.put\((\d+), (\d+)\)", quest.read_text()
    ):
        rewards.setdefault(name, {})[key] = int(num)
    out.mkdir(exist_ok=True, parents=True)
    for q in IDS:
        (path,) = src.rglob(f"Q{q:05d}_*.java")
        data = compile_trial(path, rewards)
        (out / f"{q}.json").write_text(json.dumps(data))


if __name__ == "__main__":
    prepare(Path(sys.argv[1]), Path(sys.argv[2]))
