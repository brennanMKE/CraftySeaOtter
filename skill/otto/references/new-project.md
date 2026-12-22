# Starting an app or service

Split the project into modules, choose what fills each one, and build in stages. Skip this for scripts and one-part tools. Leave out any module without a distinct job.

## 1. Plan

List the blueprints, then read the one that fits:

```bash
otto blueprints
otto blueprints mac-app
```

Write the plan in the project's root, with its real language and oldest supported system (`any` if there is no minimum):

```bash
otto plan new --blueprint mac-app --lang swift --target macos=14
```

If no blueprint fits, don't force one: list the modules and their jobs yourself. If `.otto/modules.yaml` already exists, read it with `otto plan` and continue from there.

In `.otto/modules.yaml`:

1. Delete the optional modules this project doesn't need, and their names from `depends_on`.
2. For each module left, look up candidates as SKILL.md describes. `find` now takes the minimum versions from the plan. If a built-in you expect is missing, it may need a newer system: search again with `--target macos=any`, and tell the person if raising the minimum would help.
3. Set `choice` to a card's id, or to `build` for the project's own code, a component without a card, or several components together. Name them in `reason`.
4. Write the interface file, `docs/modules/<module>.md`, in at most a page: its job, what it is not responsible for, its operations and data, its errors, and the tests any implementation must pass. Use the project's terms, not a package's. `otto modules` describes every module's usual interface; its output is long, so run it once.

```bash
otto plan check
```

Exit code 4 means it found problems. Fix them before building. It checks the plan, not the code.

## 2. Agree

Show the person the modules, the choices and the reasons in a short list, and ask only about what they must decide. If they aren't an engineer, use plain words:

- A module is one part with one job. An interface is like a wall outlet: a lamp needs the shape of the outlet, not the wiring.
- Say what a choice means for them: "Apple's Keychain keeps your token. It is part of macOS, so there is nothing to install or update."
- Say what each stage will let them see or try.

## 3. Build in stages

| Stage | Like a house's | Work | Done when |
|---|---|---|---|
| `foundation` | concrete | config, logging, data model, test setup | The empty app starts and its tests run |
| `frame` | studs | interfaces, each with a stub | The app runs end to end on stubs |
| `systems` | plumbing | replace stubs with the chosen components | Each passes the same interface tests as its stub |
| `enclosure` | walls | screens or pages, navigation, access checks, errors | A person can move through it; denied access is tested |
| `fixtures` | kitchen | features | Each has tests and imports no other feature |

- Take one small feature through all five stages, then add more.
- Work on one module at a time, and update its `status` in the plan: `planned`, `stubbed`, `integrated`.
- Dependencies point one way. Two modules that need each other are one module, or a third is missing.
- If an interface has to change, make that a separate change and name the modules it affects.
