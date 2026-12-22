# `nmdias/feedkit`

Card `ce48d78de8bad4ad1ab40a7a323b5534b4eb0d7a885f4f15333d1e76dd23ab7a`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: FeedKit
summary: FeedKit is a Swift library for Reading and Generating RSS, Atom, and JSON feeds.
status: active
license: MIT
repo: https://github.com/nmdias/FeedKit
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
    - visionos
    - watchos
keywords:
  - feeds
  - parsing
```

## Release

```text
commit: 02a67fe6cba6aade0d430bb4d9956ed9104988ec
date: 2026-12-03T12:12:37Z
notes_url: https://github.com/nmdias/FeedKit/releases/tag/10.10.4
previous:
  -
    commit: c398889155638a4048e2aa25a99b8d1463d485a2
    date: 2026-12-03T12:12:20Z
    tag: 10.10.3
  -
    commit: bb677fc1af44356b63911e48903fc0c7b022b578
    date: 2026-10-29T09:38:11Z
    tag: 10.10.2
  -
    commit: 0ffb248b5c3df0a05e724544900d3ceb1a1f9e6d
    date: 2026-10-25T13:29:37Z
    tag: 10.10.1
  -
    commit: 0ff5dd209b850934063715ab4475ebbe60d2f3ab
    date: 2026-10-24T11:19:53Z
    tag: 10.10.0
  -
    commit: 977c98bff0a41050a229c8dc10d08bbd86b126ae
    date: 2026-10-24T10:14:08Z
    tag: 10.9.5
tag: 10.10.4
```

## Install

```text
-
  command: swift package add-dependency https://github.com/nmdias/FeedKit --from 10.10.4
  ecosystem: swift
```

## Guidance

```text
alternatives:
  - scinfu/swiftsoup: SwiftSoup.parseXML with select("item") reads feeds with &nbsp; or a bare &, and you decide per item what to do with a bad date
  - platform:apple/foundation/xmlparser, for strict XML without a package. It also stops at &nbsp;
avoid_when:
  - Reading feeds you don't control: one bad item loses the whole feed, and there is no lenient mode
pitfalls:
  - One date it can't read (yesterday, 2026-12-21 without a time, a German month name) makes Feed(string:) or Feed(data:) throw: no items at all
  - One undeclared entity such as &nbsp;, or one bare & as in Q&A, throws for the whole feed
  - An empty line before <?xml throws too. Trim white space from the text first
  - Unescaped markup in a title is dropped with its text and no error: "a <b>bold</b> word" becomes "a  word"
source: evaluator
use_when:
  - Generating RSS, Atom or JSON feeds, or reading feeds that you or a known tool produce
written_for_release: 10.10.4
```
