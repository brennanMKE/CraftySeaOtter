# `groue/grdb.swift`

Card `99fc4874f493d908560cee199168eeec0c35a28e77f47b6435364d38ac069e58`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: GRDB.swift
summary: A toolkit for SQLite databases, with a focus on application development
status: active
license: MIT
repo: https://github.com/groue/GRDB.swift
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - swift
  platform:
    - ios
    - ipados
    - macos
    - tvos
    - watchos
keywords:
  - sqlite
  - sql
  - migrations
```

## Release

```text
commit: ba709ef3c4976c5bde0eea7e997d6a7e31ac1c8d
date: 2026-11-30T10:12:05Z
notes_url: https://github.com/groue/GRDB.swift/releases/tag/v7.12.1
previous:
  -
    commit: 92a554cd0d5e8d67cb18993c6054e73fe42c066c
    date: 2026-11-01T17:29:03Z
    tag: v7.12.0
  -
    commit: b83108d10f42680d78f23fe4d4d80fc88dab3212
    date: 2026-06-18T12:15:08Z
    tag: v7.11.1
  -
    commit: 9ed8c8457e00ff9c7aedb3bf213f20a2cfdf509e
    date: 2026-06-01T06:12:32Z
    tag: v7.11.0
  -
    commit: 36e30a6f1ef10e4194f6af0cff90888526f0c115
    date: 2026-02-15T14:26:01Z
    tag: v7.10.0
  -
    commit: aa0079aeb82a4bf00324561a40bffe68c6fe1c26
    date: 2025-12-13T11:17:33Z
    tag: v7.9.0
tag: v7.12.1
```

## Install

```text
-
  command: swift package add-dependency https://github.com/groue/GRDB.swift --from 7.12.1
  ecosystem: swift
```

## Guidance

```text
avoid_when:
  - Another process also writes the file and the app must see it at once: ValueObservation only sees writes made through its own queue or pool
pitfalls:
  - Interpolation in execute(sql:) runs the value as SQL. The same text in execute(literal:) binds it. Otherwise pass arguments:
  - Text a user types isn't a valid FTS5 query: a search for c++ throws, even as a bound argument. Build it with FTS5Pattern(matchingAllTokensIn:), which is nil when there is nothing to search
  - A MutablePersistableRecord with an auto-incremented id must set it in didInsert. Without that id stays nil and the next save inserts a second row
  - The default busyMode fails at once with SQLite error 5 when another connection or process writes. Set .timeout(5) if an extension or a tool shares the file
  - Copying only the .sqlite file of a DatabasePool loses recent writes, even whole tables, which are still in the -wal file. Use backup(to:)
source: evaluator
use_when:
  - An app stores data in SQLite and needs migrations, observation of changes, full-text search or plain SQL
written_for_release: v7.12.1
```

## Minimal example

```text
var config = Configuration()
config.busyMode = .timeout(5)
let dbQueue = try DatabaseQueue(path: path, configuration: config)
var migrator = DatabaseMigrator()
migrator.registerMigration("v1") { db in
    try db.create(table: "note") { t in
        t.autoIncrementedPrimaryKey("id")
        t.column("text", .text).notNull()
    }
}
try migrator.migrate(dbQueue)
try dbQueue.write { db in try db.execute(literal: "INSERT INTO note(text) VALUES (\(text))") }
```
