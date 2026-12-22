# The otto skill

`otto/` teaches a coding agent to look up packages and built-in frameworks with the `otto` command before it writes code. The skill works without the command too: it tells the agent to carry on.

There is no release yet, so install both from a clone of this repo, with Go installed:

```bash
go install ./cmd/otto        # puts otto in $(go env GOPATH)/bin, which must be on PATH
```

The command also needs data in `~/.otto`, which `otto init`, `add` and `sync` download from a source. No public source exists yet, and without data the agent works without cards.

| Agent | For you | For one project |
|---|---|---|
| Claude Code | `~/.claude/skills/otto` | `.claude/skills/otto` |
| Codex | `~/.agents/skills/otto` | `.agents/skills/otto` |

Copy the folder there, or link it so that it follows the clone:

```bash
mkdir -p ~/.claude/skills
ln -s "$PWD/skill/otto" ~/.claude/skills/otto
```

Start a new session afterwards.

## Changing it

The text is loaded into an agent's context, so each line has to change what the agent does. After a change to the skill or the CLI, run:

```bash
go test ./skill
```

The test builds `otto`, runs every command the skill shows against an index made from `ledger/`, and compares the skill's module list with the catalogue. Commands under the `otto:pending` marker may be missing from the CLI; the test names those that have arrived, so they can be checked and moved.
