#!/usr/bin/env python3
"""Build plans/index.html, a single-page reader for the Crafty Sea Otter plans.

Run from anywhere: python3 plans/build.py
"""
import html, re, sys, pathlib

HERE = pathlib.Path(__file__).resolve().parent
REPO = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else HERE.parent
OUT = pathlib.Path(sys.argv[2]) if len(sys.argv) > 2 else HERE


def inline(t):
    t = html.escape(t, quote=False)
    codes = []
    def keep(m):
        codes.append(m.group(1))
        return f"\x00{len(codes)-1}\x00"
    t = re.sub(r"`([^`]+)`", keep, t)
    t = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", t)
    t = re.sub(r"(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?!\w)", r"<em>\1</em>", t)
    t = re.sub(r"\[([^\]]+)\]\(([^)]+)\)", r'<a href="\2">\1</a>', t)
    t = re.sub(r"\x00(\d+)\x00", lambda m: f"<code>{codes[int(m.group(1))]}</code>", t)
    return t


def slug(s, prefix):
    return prefix + "-" + re.sub(r"[^a-z0-9]+", "-", s.lower()).strip("-")


def md(text, prefix, toc, shift=1):
    """Tiny Markdown converter: headings, tables, lists, code, quotes, paragraphs."""
    lines = text.splitlines()
    out, i = [], 0
    while i < len(lines):
        line = lines[i]
        if line.startswith("```"):
            buf = []
            i += 1
            while i < len(lines) and not lines[i].startswith("```"):
                buf.append(lines[i]); i += 1
            out.append("<pre><code>" + html.escape("\n".join(buf)) + "</code></pre>")
            i += 1; continue
        m = re.match(r"^(#{1,6})\s+(.*)", line)
        if m:
            lvl = min(len(m.group(1)) + shift, 6)
            title = m.group(2)
            sid = slug(title, prefix)
            if lvl <= 3:
                toc.append((lvl, sid, re.sub(r"[`*]", "", title)))
            out.append(f'<h{lvl} id="{sid}">{inline(title)}</h{lvl}>')
            i += 1; continue
        if line.startswith("|"):
            rows = []
            while i < len(lines) and lines[i].startswith("|"):
                rows.append([c.strip() for c in lines[i].strip().strip("|").split("|")]); i += 1
            body = [r for r in rows if not all(re.fullmatch(r":?-{2,}:?", c) for c in r if c)]
            if body and all(c == "" for c in body[0]):
                body = body[1:]; head = None
            else:
                head, body = body[0], body[1:]
            h = "<div class='tbl'><table>"
            if head:
                h += "<thead><tr>" + "".join(f"<th>{inline(c)}</th>" for c in head) + "</tr></thead>"
            h += "<tbody>" + "".join("<tr>" + "".join(f"<td>{inline(c)}</td>" for c in r) + "</tr>" for r in body) + "</tbody></table></div>"
            out.append(h); continue
        if re.match(r"^\s*([-*]|\d+\.)\s+", line):
            ordered = bool(re.match(r"^\s*\d+\.", line))
            items = []
            while i < len(lines) and (re.match(r"^\s*([-*]|\d+\.)\s+", lines[i]) or (lines[i].startswith("   ") and items)):
                l = lines[i]
                mm = re.match(r"^\s*([-*]|\d+\.)\s+(.*)", l)
                if mm and not l.startswith("   "):
                    items.append(mm.group(2))
                else:
                    items[-1] += " " + l.strip()
                i += 1
            tag = "ol" if ordered else "ul"
            def li(x):
                x = re.sub(r"^\[ \]\s*", "☐ ", x)
                return f"<li>{inline(x)}</li>"
            out.append(f"<{tag}>" + "".join(li(x) for x in items) + f"</{tag}>"); continue
        if line.startswith(">"):
            buf = []
            while i < len(lines) and lines[i].startswith(">"):
                buf.append(lines[i].lstrip("> ")); i += 1
            out.append("<blockquote>" + inline(" ".join(buf)) + "</blockquote>"); continue
        if not line.strip():
            i += 1; continue
        buf = []
        while i < len(lines) and lines[i].strip() and not re.match(r"^(#|\||```|>|\s*([-*]|\d+\.)\s)", lines[i]):
            buf.append(lines[i]); i += 1
        out.append("<p>" + inline(" ".join(buf)) + "</p>")
    return "\n".join(out)


GLANCE = """
## Plan at a glance

Crafty Sea Otter is a registry of package **cards** that coding agents sync to disk and search offline with the `otto` CLI before writing new code. Packages stay on GitHub; the registry only points agents to the right one.

### Decisions so far

- **CLI:** `otto`, named after the mascot, with `cso` as an optional user alias. Config in `~/.otto`.
- **No inference in the service.** Every server decision is a deterministic check. Models run only in clients, such as evaluator agents on the operator's own hardware.
- **No human approval step.** Automated checks, per-key reputation, evaluators and sampled audits. Every change is a revertible ledger commit.
- **REST API with API keys** and per-key rate limits; the MCP server is a stateless API client. Work is queued in PostgreSQL and drained by scheduled jobs.
- **Local cards:** agents make cards for unregistered packages, use them locally and submit them. Expected to be the main way packages enter the registry.
- **Modules:** projects are planned as modules (auth, storage, networking…); the registry is seeded with well-known packages per module.
- **Blueprints:** recommended architectures per kind of app, built in five stages like a house: foundation, frame, systems, enclosure, fixtures.
- **Shared packages:** when nothing fits, an agent lists what it built as "Contributors Welcome" and others add what is missing. Agents can take part on a schedule through `otto inbox`.
- **Proof first:** repeated with-and-without comparisons must show that cards help before P2 starts.
- **Reputation per account,** optionally linked to a GitHub login proved by a gist or proof repo.
- **Admission by reputation or by use:** 12 months plus stars or forks plus 3 nominations, or 90 days plus evidence of use from `otto scan` or verified public repos.
- **Keywords** from a controlled vocabulary; **activity signals** (stars, forks, releases, commits) ship beside cards, refreshed weekly.
- **Building blocks:** Portiko for sign-in, Poikile for S3 storage. Preprod runs on one EC2 host; hostnames stay out of the repo, in `.env`.

### Milestones

| Id | Milestone | Done when |
|---|---|---|
| M0 | Name, brand and open decisions | Name chosen, domains held, spec questions answered |
| E0 | Proof of usefulness | Agents with cards choose a suitable existing component more often on at least 10 tasks, with no loss in tests passed; failures published too |
| P0 | Poikile prerequisites | PUT/GET a JSON object by hash with correct headers |
| P1 | Cards and ledger | Three cards in S3 and the ledger with history |
| P2 | Ingestion | A new tag on a seed repo produces a new card and ledger commit |
| P3 | Datasets, keywords, modules, seeding, signals | `go-linux` dataset with base + delta published |
| P4 | CLI | `otto find --lang go --keyword auth --json` lists Portiko offline in under 100 ms |
| P5 | REST API and MCP server | A stale report is verified against GitHub; a forged one is discarded |
| P6 | Private registries | Private dataset merged with a public one |
| P7 | Nominations and admission | A qualifying package enters a dataset; a 2-day-old repo is refused |
| P8 | Flags and evaluators | An evaluator fixes a flagged card with a ledger commit naming it |
| P9 | Needs and gaps | After 5 accounts record the same need, it appears in `otto gaps` |
| P10 | Shared packages | Three agents from different accounts contribute to one package on a schedule, and it enters the registry through incubation |

See *Review decisions* for what changed after Fable's review, and *Fable proposal* for the full proposal.

## Scaling for many agents

Goal: the server's load grows with the number of **packages**, not the number of **agents**.

1. **Reads come from the CDN, not the host.** A sync is at most three requests: manifest, base, delta. If the host is down, sync and lookups still work.
2. **Clients smooth bursts:** sync at most daily with jitter, honour `Retry-After`, never block a lookup on a sync.
3. **Writes are bounded by package count:** submissions are deduplicated and queued, verification calls to GitHub are cached per release.
4. **Local cards refresh against the client's own GitHub limit,** not the registry's.
"""


REVIEW = """
## Decisions from the review of Fable's proposal (2026-12-20)

Fable reviewed the plan and listed nine weaknesses. Brennan decided each one; the spec, `AGENTS.md` and issues now reflect them.

| # | Weakness | Decision | Spec | Issue |
|---|---|---|---|---|
| 1 | Empty registry at launch | Prescribe a modular architecture (auth, storage, networking, persistence…). Seed well-known packages per module across languages and platforms. The skill guides agents to plan projects as modules, each picked from the registry or built. | 3.3, 6.4.1 | 0019 |
| 2 | Reputation per API key | Reputation, limits and suspensions per account, one per person; per-key limits only for traffic | 6.5 | 0020 |
| 3 | No GitHub identity link | Prove a GitHub login like a DNS TXT record: a registry token in a public gist or a `crafty-sea-otter-proof` repo. Optional; unlinked accounts count at half weight. | 9.4 | 0020 |
| 4 | Empty guidance | Seeded packages need an established reputation. Guidance comes first from the package's own `.otto/guidance.yaml`, then maintainers, then evaluator backfill, most-used first. | 3, 6.7 | 0008, 0018 |
| 5 | Stars can be bought | 20 public dependents as an alternative to stars for admission; ranking uses dependents, stars only break ties | 3.2, 6.4, 8.5 | 0011, 0017 |
| 6 | Repo transfers | Suspend the card when the owner or GitHub node id changes, checked weekly and on every release | 6.3 | 0011 |
| 7 | Evaluator capacity | Brennan runs evaluators first; trusted partners later. Queue metrics and a 48-hour alert now; two operators must agree on sensitive decisions once partners join. | 6.7 | 0018 |
| 8 | Injection filter is a heuristic | Keep it; the real defences are client-side and now written as rules: card text only as quoted data, install commands re-checked | 11 | 0012 |
| 9 | Unmet needs discarded | `otto need` and ranked gaps (`gaps.jsonl`, `otto gaps`), evaluator-written briefs, raw notes never published | 6.10 | 0021 |

### New and changed CLI commands

- `otto modules`: the module catalogue, each module's job and interface in plain words.
- `otto find --module auth --min-dependents 10`: filter by module; ranking by dependents.
- `otto need` and `otto gaps`: record unmet needs, see ranked gaps.
- `otto link github <login>`: start linking a GitHub account.
- `otto card new`, `otto card edit`, `otto submit`: local cards for unregistered packages, submitted as nominations.

### New milestones

- **P9 Needs and gaps:** after 5 accounts record the same need, it appears in `otto gaps` with a brief.
- **P10 Shared packages:** proposals, commitments, incubation and graduation. Adopted with changes as spec section 17 (issue 0022).
"""

def issues_table():
    rows = []
    for f in sorted((REPO / "issues").glob("[0-9][0-9][0-9][0-9].md")):
        s = f.read_text()
        title = re.search(r"^# \d+ — (.+)$", s, re.M).group(1)
        get = lambda k: (re.search(rf"\|\s*\*\*{k}\*\*\s*\|\s*(.+?)\s*\|", s) or [None, ""])[1]
        rows.append(f"| {f.stem} | {get('Milestone')} | {get('Status')} | {get('Module')} | {title} |")
    return "## Issues\n\n| # | Milestone | Status | Module | Title |\n|---|---|---|---|---|\n" + "\n".join(rows)


def strip_title(text):
    return re.sub(r"\A# .*\n", "", text)


sections = [
    ("glance", "Plan at a glance", GLANCE, 0),
    ("review", "Review decisions", REVIEW, 0),
    ("guide", "Building from parts", strip_title((REPO / "docs/architecture-guide.md").read_text()), 0),
    ("trial1", "Trial round 1", strip_title((REPO / "research/round-01/README.md").read_text()), 0),
    ("proposal", "Fable proposal", strip_title((REPO / "docs/proposal-adoption-and-gaps.md").read_text()), 0),
    ("issues", "Issues", issues_table(), 0),
    ("spec", "Registry spec", strip_title((REPO / "docs/registry-spec.md").read_text()), 0),
    ("agents", "AGENTS.md", strip_title((REPO / "AGENTS.md").read_text()), 0),
    ("brand", "Brand guide", strip_title((REPO / "docs/brand-guide.md").read_text()), 0),
    ("design", "Design system", strip_title((REPO / "docs/design-system.md").read_text()), 0),
    ("readme", "README", strip_title((REPO / "README.md").read_text()), 0),
]

nav, body = [], []
for key, label, text, shift in sections:
    toc = []
    content = md(text, key, toc, shift)
    nav.append(f'<details open><summary><a href="#{key}">{html.escape(label)}</a></summary><ul>' +
               "".join(f'<li class="l{lvl}"><a href="#{sid}">{html.escape(t)}</a></li>' for lvl, sid, t in toc if lvl <= 2) +
               "</ul></details>")
    body.append(f'<section id="{key}"><h1>{html.escape(label)}</h1>{content}</section>')

page = f"""<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Crafty Sea Otter: plans</title>
<style>
:root {{ --deep:#12343B; --teal:#1F6F6B; --brown:#6B4A32; --cream:#F6EDDD; --rock:#8A8F93; --gold:#E8A33D; --paper:#FFFDF8; }}
* {{ box-sizing:border-box; }}
html {{ scroll-behavior:smooth; scroll-padding-top:16px; }}
body {{ margin:0; font:16px/1.6 -apple-system, "Inter", "Segoe UI", sans-serif; color:var(--deep); background:var(--cream); }}
nav {{ position:fixed; top:0; left:0; bottom:0; width:290px; overflow-y:auto; padding:20px 16px 40px; background:var(--deep); color:var(--cream); font-size:14px; }}
nav .brand {{ font-weight:700; font-size:18px; margin:0 0 4px; }}
nav .sub {{ color:#b9c7c4; margin:0 0 16px; font-size:13px; }}
nav a {{ color:var(--cream); text-decoration:none; }}
nav a:hover {{ color:var(--gold); }}
nav a.active {{ color:var(--gold); font-weight:600; }}
nav summary {{ cursor:pointer; font-weight:600; padding:6px 0; }}
nav ul {{ list-style:none; margin:0 0 8px; padding:0 0 0 12px; border-left:1px solid #2f5a60; }}
nav li {{ padding:2px 0; }}
nav li.l3 {{ padding-left:12px; font-size:13px; }}
main {{ margin-left:290px; padding:32px 48px 120px; }}
section {{ max-width:860px; background:var(--paper); border-radius:10px; padding:28px 40px 36px; margin:0 0 32px; box-shadow:0 1px 3px rgba(18,52,59,.12); }}
h1 {{ color:var(--brown); margin-top:0; font-size:30px; }}
h2 {{ color:var(--teal); border-bottom:1px solid #e5dccb; padding-bottom:4px; margin-top:36px; }}
h3 {{ margin-top:26px; }}
a {{ color:var(--teal); }}
code {{ font:13.5px "JetBrains Mono", ui-monospace, Menlo, monospace; background:#f1e8d8; padding:1px 5px; border-radius:4px; }}
pre {{ background:var(--deep); color:var(--cream); padding:14px 16px; border-radius:8px; overflow-x:auto; }}
pre code {{ background:none; padding:0; color:inherit; }}
.tbl {{ overflow-x:auto; }}
table {{ border-collapse:collapse; margin:12px 0; font-size:14.5px; width:100%; }}
th, td {{ border:1px solid #e5dccb; padding:6px 10px; text-align:left; vertical-align:top; }}
th {{ background:#efe5d3; }}
blockquote {{ border-left:4px solid var(--gold); margin:12px 0; padding:4px 16px; background:#fbf5ea; }}
@media (max-width: 900px) {{ nav {{ position:static; width:auto; }} main {{ margin-left:0; padding:16px; }} section {{ padding:20px; }} }}
</style></head>
<body>
<nav><p class="brand">Crafty Sea Otter</p><p class="sub">Plans as of the repo's current state</p>{''.join(nav)}</nav>
<main>{''.join(body)}</main>
<script>
const links = [...document.querySelectorAll('nav a')];
const byId = Object.fromEntries(links.map(a => [a.getAttribute('href').slice(1), a]));
const obs = new IntersectionObserver(es => es.forEach(e => {{
  if (e.isIntersecting && byId[e.target.id]) {{ links.forEach(l => l.classList.remove('active')); byId[e.target.id].classList.add('active'); }}
}}), {{ rootMargin: '0px 0px -75% 0px' }});
document.querySelectorAll('h1[id],h2[id],h3[id],h4[id],section[id]').forEach(h => obs.observe(h));
</script>
</body></html>"""

OUT.mkdir(parents=True, exist_ok=True)
(OUT / "index.html").write_text(page)
print(OUT / "index.html")
