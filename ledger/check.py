"""Validate the ledger's vocabulary, seed lists and built-in cards.

    uv run --with pyyaml ledger/check.py [ledger-directory]

Works offline: seed facts are judged as recorded, on the date they were checked.
Prints every problem it finds and exits 1 if there is one.
"""

import datetime as dt
import json
import re
import sys
from collections import Counter
from pathlib import Path

import yaml

STAGES = ["foundation", "frame", "systems", "enclosure", "fixtures"]
BUILTIN_KINDS = {"apple": "platform", "microsoft": "platform", "linux": "platform",
                 "go": "stdlib", "swift": "stdlib"}
ECOSYSTEMS = {"go", "swift"}
PLATFORMS = {"ios", "ipados", "linux", "macos", "tvos", "visionos", "watchos", "windows"}
MIN_STARS = 1000
MIN_DEPENDENTS = 100
RELEASE_MONTHS = 12
# A package with this many times the usual adoption may have an older release.
WIDELY_USED = 10
WIDELY_USED_RELEASE_MONTHS = 36
# Seeds admitted by an older release come on top of these.
MAX_PER_MODULE = 10
MAX_LEVELS = 2
CARD_KEYWORDS = 8
# Vendors and languages whose built-in cards are generated (cmd/otto-builtin).
CARDED = {"apple", "go"}

SLUG = re.compile(r"[a-z0-9]+(-[a-z0-9]+)*")
REPO = re.compile(r"[A-Za-z0-9-]+/[A-Za-z0-9._-]+")
BUILTIN = re.compile(r"(platform|stdlib):([a-z]+)/[a-z0-9]+([./-][a-z0-9]+)*")

errors = []


def error(where, message):
    errors.append(f"{where}: {message}")


class StrictLoader(yaml.SafeLoader):
    """YAML keeps the last of two equal keys without a word; report it instead."""


def strict_mapping(loader, node, deep=False):
    keys = [loader.construct_object(k, deep=True) for k, _ in node.value]
    for key, count in Counter(keys).items():
        if count > 1:
            raise yaml.constructor.ConstructorError(
                None, None, f"duplicate key {key!r}", node.start_mark)
    return yaml.SafeLoader.construct_mapping(loader, node, deep=True)


StrictLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, strict_mapping)


def load(path):
    try:
        data = yaml.load(path.read_text(encoding="utf-8"), StrictLoader)
    except (OSError, yaml.YAMLError) as exc:
        error(path.name, f"cannot read: {exc}")
        return {}
    if not isinstance(data, dict):
        error(path.name, "top level must be a mapping")
        return {}
    if data.get("schema") != 1:
        error(path.name, "schema must be 1")
    return data


def fields(where, item, required, optional=()):
    """Report missing, empty and unknown fields. False if a required one is missing."""
    if not isinstance(item, dict):
        error(where, "must be a mapping")
        return False
    missing = [f for f in required if item.get(f) in (None, "", [])]
    for f in missing:
        error(where, f"missing {f}")
    for f in sorted(set(item) - set(required) - set(optional)):
        error(where, f"unknown field {f}")
    return not missing


def unique(where, names):
    for name, count in Counter(names).items():
        if count > 1:
            error(where, f"{name} is listed {count} times")


def cycle(graph):
    """Return one cycle in {node: [node]} as a list, or None."""
    done, path = set(), []

    def visit(node):
        if node in path:
            return path[path.index(node):] + [node]
        if node in done:
            return None
        path.append(node)
        for nxt in graph.get(node, []):
            found = visit(nxt)
            if found:
                return found
        path.pop()
        done.add(node)
        return None

    for start in graph:
        found = visit(start)
        if found:
            return found
    return None


def check_keywords(data):
    """Return {keyword: parent or None}."""
    parents, owner = {}, {}
    entries = data.get("keywords") or []
    names = [e.get("keyword") for e in entries if isinstance(e, dict)]
    unique("keywords.yaml", names)
    for entry in entries:
        name = entry.get("keyword") if isinstance(entry, dict) else entry
        where = f"keywords.yaml {name}"
        if not fields(where, entry, ["keyword", "meaning"], ["parent", "synonyms"]):
            continue
        parents[name] = entry.get("parent")
        if "\n" in entry["meaning"].strip():
            error(where, "meaning must be one line")
        for word in [name, *(entry.get("synonyms") or [])]:
            if not isinstance(word, str) or not SLUG.fullmatch(word):
                error(where, f"{word!r} must be lowercase words joined by hyphens")
        for word in entry.get("synonyms") or []:
            if word in names:
                error(where, f"synonym {word} is also a keyword")
            if word in owner:
                error(where, f"synonym {word} already belongs to {owner[word]}")
            owner[word] = name
    for name, parent in parents.items():
        if parent and parent not in parents:
            error(f"keywords.yaml {name}", f"unknown parent {parent}")
    loop = cycle({k: [p] if p else [] for k, p in parents.items()})
    if loop:
        error("keywords.yaml", "parent cycle: " + " -> ".join(loop))
    else:
        for name in parents:
            levels, at = 1, parents.get(name)
            while at in parents:
                levels, at = levels + 1, parents[at]
            if levels > MAX_LEVELS:
                error(f"keywords.yaml {name}", f"{levels} levels deep, at most {MAX_LEVELS}")
    return parents


def check_modules(data, parents):
    """Return the set of module names."""
    entries = data.get("modules") or []
    names = [e.get("module") for e in entries if isinstance(e, dict)]
    unique("modules.yaml", names)
    for entry in entries:
        name = entry.get("module") if isinstance(entry, dict) else entry
        where = f"modules.yaml {name}"
        if not fields(where, entry, ["module", "job", "not_responsible_for", "interface",
                                     "keywords", "builtins"]):
            continue
        if name not in parents:
            error(where, "is not a keyword")
        elif parents[name]:
            error(where, f"must be a top-level keyword, but its parent is {parents[name]}")
        unique(where, entry["keywords"])
        children = {k for k, p in parents.items() if p == name}
        for k in sorted(set(entry["keywords"]) - children):
            error(where, f"keyword {k} is not a child of {name} in keywords.yaml")
        for k in sorted(children - set(entry["keywords"])):
            error(where, f"child keyword {k} is missing")
        for key in sorted(set(BUILTIN_KINDS) - set(entry["builtins"])):
            error(where, f"builtins has no {key} list (use [] for none)")
        for key, ids in entry["builtins"].items():
            if key not in BUILTIN_KINDS:
                error(where, f"unknown builtins key {key}")
                continue
            unique(f"{where} builtins", ids or [])
            for bid in ids or []:
                match = BUILTIN.fullmatch(bid)
                if not match or match.group(1, 2) != (BUILTIN_KINDS[key], key):
                    error(where, f"built-in id {bid} must look like {BUILTIN_KINDS[key]}:{key}/name")
    for name in sorted(k for k, p in parents.items() if not p and k not in names):
        error(f"keywords.yaml {name}", "top-level keyword has no module")
    return set(names)


def check_builtins(root, parents, modules):
    """Check the built-in cards' keywords, and that modules.yaml names real cards."""
    ids = set()
    for path in sorted((root / "builtin").rglob("*.json")):
        where = str(path.relative_to(root))
        try:
            card = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as exc:
            error(where, f"cannot read: {exc}")
            continue
        ids.add(card.get("package_id"))
        keywords = card.get("keywords") or []
        if not 0 < len(keywords) <= CARD_KEYWORDS:
            error(where, f"{len(keywords)} keywords, needs 1 to {CARD_KEYWORDS}")
        unique(where, keywords)
        for k in keywords:
            if k not in parents:
                error(where, f"unknown keyword {k}")
    if not ids:
        error("builtin", "no cards found")
    for entry in modules.get("modules") or []:
        for key, wanted in (entry.get("builtins") or {}).items():
            for bid in wanted or []:
                if key in CARDED and bid not in ids:
                    error(f"modules.yaml {entry.get('module')}", f"{bid} has no card in builtin")
    print(f"{len(ids)} built-in cards")


def check_blueprints(data, modules):
    if data.get("stages") != STAGES:
        error("blueprints.yaml", f"stages must be {STAGES}")
    entries = data.get("blueprints") or []
    unique("blueprints.yaml", [b.get("id") for b in entries])
    for blueprint in entries:
        where = f"blueprints.yaml {blueprint.get('id')}"
        if not fields(where, blueprint, ["id", "title", "use_when", "avoid_when", "modules"]):
            continue
        rows = {}
        unique(where, [row.get("module") for row in blueprint["modules"]])
        for row in blueprint["modules"]:
            at = f"{where}/{row.get('module')}"
            if not fields(at, row, ["module", "stage"], ["optional", "depends_on"]):
                continue
            rows[row["module"]] = row
            if row["module"] not in modules:
                error(at, "unknown module")
            if row["stage"] not in STAGES:
                error(at, f"unknown stage {row['stage']}")
            if not isinstance(row.get("optional", False), bool):
                error(at, "optional must be true or false")
        for name, row in rows.items():
            at = f"{where}/{name}"
            unique(at, row.get("depends_on") or [])
            for dep in row.get("depends_on") or []:
                if dep not in rows:
                    error(at, f"depends on {dep}, which is not in this blueprint")
                    continue
                if row["stage"] in STAGES and rows[dep]["stage"] in STAGES and \
                        STAGES.index(rows[dep]["stage"]) > STAGES.index(row["stage"]):
                    error(at, f"depends on {dep}, which is built in a later stage")
                if rows[dep].get("optional") and not row.get("optional"):
                    error(at, f"is required but depends on optional {dep}")
        loop = cycle({n: r.get("depends_on") or [] for n, r in rows.items()})
        if loop:
            error(where, "dependency cycle: " + " -> ".join(loop))
    return entries


def years_before(day, months):
    """The same day a number of whole years, given in months, earlier."""
    year = day.year - months // 12
    try:
        return day.replace(year=year)
    except ValueError:  # 29 February
        return day.replace(year=year, day=28)


def check_seeds(path, modules, parents):
    data = load(path)
    eco = data.get("ecosystem")
    if eco not in ECOSYSTEMS or eco != path.stem:
        error(path.name, f"ecosystem {eco} must match the file name")
    seen, counts, older = [], Counter(), Counter()
    for seed in data.get("seeds") or []:
        where = f"{path.name} {seed.get('repo')}"
        required = ["module", "repo", "repo_id", "keywords", "license", "created", "stars",
                    "latest_tag", "latest_tag_date", "archived", "fork", "source", "checked"]
        if eco == "go":
            required.append("package")
        if not fields(where, seed, required, ["dependents", "platform"]):
            continue
        seen.append(seed["repo"].lower())
        if not REPO.fullmatch(seed["repo"]):
            error(where, "repo must be owner/name")
        if seed["module"] not in modules:
            error(where, f"unknown module {seed['module']}")
        unique(where, seed["keywords"])
        for k in seed["keywords"]:
            if k not in parents:
                error(where, f"unknown keyword {k}")
        if not any(seed["module"] in (k, parents.get(k)) for k in seed["keywords"]):
            error(where, f"no keyword belongs to its module {seed['module']}")
        unique(where, seed.get("platform") or [])
        for p in seed.get("platform") or []:
            if p not in PLATFORMS:
                error(where, f"unknown platform {p}")
        if seed["archived"] is not False:
            error(where, "is archived")
        if seed["fork"] is not False:
            error(where, "is a fork")
        dates = [seed["created"], seed["latest_tag_date"], seed["checked"]]
        if not all(type(d) is dt.date for d in dates):
            error(where, "created, latest_tag_date and checked must be dates")
            continue
        created, tagged, checked = dates
        if created > years_before(checked, 12):
            error(where, f"created {created}, less than 12 months before {checked}")
        used = 0
        if "dependents" in seed:
            dep = seed["dependents"]
            if fields(f"{where} dependents", dep, ["count", "package", "source"]):
                used = dep["count"]
        if not (type(seed["stars"]) is int and type(used) is int):
            error(where, "stars and dependents.count must be whole numbers")
            continue
        if seed["stars"] < MIN_STARS and used < MIN_DEPENDENTS:
            error(where, f"{seed['stars']} stars and {used} dependents: "
                         f"needs {MIN_STARS} stars or {MIN_DEPENDENTS} dependents")
        widely = (seed["stars"] >= WIDELY_USED * MIN_STARS
                  or used >= WIDELY_USED * MIN_DEPENDENTS)
        months = WIDELY_USED_RELEASE_MONTHS if widely else RELEASE_MONTHS
        if not years_before(checked, months) <= tagged <= checked:
            error(where, f"latest tag {tagged} is not in the {months} months before {checked}")
        if tagged < years_before(checked, RELEASE_MONTHS):
            older[seed["module"]] += 1
        else:
            counts[seed["module"]] += 1
    for module, count in counts.items():
        if count > MAX_PER_MODULE:
            error(path.name, f"{module} has {count} seeds with a release in the last "
                             f"{RELEASE_MONTHS} months, at most {MAX_PER_MODULE}")
    counts += older
    for item in data.get("rejected") or []:
        where = f"{path.name} rejected {item.get('repo')}"
        if fields(where, item, ["module", "repo", "stars", "reason", "checked"]):
            seen.append(item["repo"].lower())
            if item["module"] not in modules:
                error(where, f"unknown module {item['module']}")
    unique(path.name, seen)
    gaps = [m for m in sorted(modules) if not counts[m]]
    few = [f"{m} {counts[m]}" for m in sorted(modules) if 0 < counts[m] < 5]
    print(f"{path.name}: {sum(counts.values())} seeds "
          f"({sum(older.values())} by the older-release rule), {len(data.get('rejected') or [])} rejected; "
          f"under 5: {', '.join(few) or 'none'}; empty: {', '.join(gaps) or 'none'}")


def main():
    root = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parent
    parents = check_keywords(load(root / "vocab/keywords.yaml"))
    catalogue = load(root / "vocab/modules.yaml")
    modules = check_modules(catalogue, parents)
    check_builtins(root, parents, catalogue)
    blueprints = check_blueprints(load(root / "vocab/blueprints.yaml"), modules)
    print(f"{len(parents)} keywords, {len(modules)} modules, {len(blueprints)} blueprints")
    seeds = sorted((root / "seeds").glob("*.yaml"))
    if not seeds:
        error("seeds", "no seed lists found")
    for path in seeds:
        check_seeds(path, modules, parents)
    for line in errors:
        print("ERROR", line)
    print(f"{len(errors)} errors" if errors else "ok")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
