# `jpsim/yams`

Card `fd7456abd4de3afc4c2db002704f5f5d13d0f4f672411c2a79858337c5c80f0d`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: Yams
summary: A Sweet and Swifty YAML parser.
status: active
license: MIT
repo: https://github.com/jpsim/Yams
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - swift
    - c
  platform:
    - ios
    - ipados
    - macos
    - tvos
    - visionos
    - watchos
keywords:
  - yaml
  - config-files
```

## Release

```text
commit: ec58c1dfc0eed69642d2a68458449e72edcdcabf
date: 2026-12-16T21:28:58Z
notes_url: https://github.com/jpsim/Yams/releases/tag/6.4.1
previous:
  -
    commit: 1d2a0fc0889e68c31b993648defa8f4c3af6f149
    date: 2026-12-16T18:14:31Z
    tag: 6.4.0
  -
    commit: 0c06d41d2d1e8702deef9b03736a80148390c7a0
    date: 2026-12-16T14:42:48Z
    tag: 6.3.1
  -
    commit: a2bfbce1e81b25c497111762e8082d1062c9cee0
    date: 2026-12-01T19:42:29Z
    tag: 6.3.0
  -
    commit: a27b21e0c81c5bf42049b897a62aaf387e80f279
    date: 2026-05-26T16:15:14Z
    tag: 6.2.2
  -
    commit: deaf82e867fa2cbd3cd865978b079bfcf384ac28
    date: 2026-02-05T22:28:57Z
    tag: 6.2.1
tag: 6.4.1
```

## Install

```text
-
  command: swift package add-dependency https://github.com/jpsim/Yams --from 6.4.1
  ecosystem: swift
```

## Guidance

```text
pitfalls:
  - Yams.load guesses types and changes values: NO becomes false, version 1.10 becomes 1.1, 12:30 becomes 750, zip code 01234 becomes 668 (octal), a date becomes a Date. Decode into a type with String fields, which keeps the text
  - load_all ends at a broken document without throwing, so the rest is lost silently. Check the sequence's error after the loop, or use YAMLDecoder.decodeAll, which throws
  - Aliases are expanded without a limit: a 306-byte file gave 531,441 values. Limit the size of untrusted input, and refuse aliases if you don't need them
  - load returns nil for an empty file or one with only comments. Treat that as an empty configuration, not as a failed cast
  - YAMLDecoder ignores unknown keys, so a misspelled option has no effect. Compare the keys with the ones you know and warn
source: evaluator
use_when:
  - Reading and writing YAML files, best with YAMLDecoder and Codable types
written_for_release: 6.4.1
```

## Minimal example

```text
struct Config: Codable { var country: String; var version: String }
let config = try YAMLDecoder().decode(Config.self, from: text)
let documents = try YAMLDecoder().decodeAll(Config.self, from: stream)
```
