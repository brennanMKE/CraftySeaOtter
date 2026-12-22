# `scinfu/swiftsoup`

Card `90b4ad37131a4f0bbde8a1ee9ce3154f34128cb91ab71218048f5ad0316538e7`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: SwiftSoup
summary: SwiftSoup: Pure Swift HTML Parser, with best of DOM, CSS, and jquery (Supports Linux, iOS, Mac, tvOS, watchOS)
status: active
license: MIT
repo: https://github.com/scinfu/SwiftSoup
docs:
  agents: AGENTS.md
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
  - html
  - parsing
```

## Release

```text
commit: 55eb40465437a832f1d1c8b633fae1ee4adac5f4
date: 2026-12-20T00:25:36Z
notes_url: https://github.com/scinfu/SwiftSoup/releases/tag/2.15.1
previous:
  -
    commit: 0f2673d141da653f5a0747525524dbed72dbc4ff
    date: 2026-12-10T19:19:36Z
    tag: 2.15.0
  -
    commit: 169503c8921661c52905576259908964b40792b6
    date: 2026-12-10T17:52:07Z
    tag: 2.14.9
  -
    commit: 73399b41161da90a1b1644b04cdd84d2ad2b7679
    date: 2026-12-07T23:44:47Z
    tag: 2.14.8
  -
    commit: 684eb34bf7e9ecf641844fb2e0a3d9cbce129529
    date: 2026-12-07T20:35:10Z
    tag: 2.14.7
  -
    commit: da4b62c024f68c5689012140e557eeda0c654774
    date: 2026-12-07T20:32:44Z
    tag: 2.14.6
tag: 2.15.1
```

## Install

```text
-
  command: swift package add-dependency https://github.com/scinfu/SwiftSoup --from 2.15.1
  ecosystem: swift
```

## Guidance

```text
pitfalls:
  - text() decodes entities: the harmless text &lt;img onerror=...&gt; becomes a live tag if you put the result into HTML. Use Entities.escape(text), or clean with Whitelist.none(), which returns escaped text
  - clean without a base URL drops the href of every relative link, without an error, and absUrl returns an empty string. Pass the page's URL to clean and parse
  - parse switches to the XML parser when the text starts with <?xml, as many XHTML pages do. Then no <tbody> is added and an unclosed <br> swallows what follows. Pass Parser.htmlParser() for web pages
  - The HTML parser adds <tbody>, so "table > tr" finds nothing. Use "table tr"
  - text() turns <br> and paragraph ends into spaces. To keep lines, read the blocks one by one
source: evaluator
use_when:
  - Reading data out of HTML you don't control, with CSS selectors
  - Cleaning untrusted HTML down to allowed tags before showing it: SwiftSoup.clean with a Whitelist
  - Reading broken XML that XMLParser refuses, with an undeclared entity such as &nbsp; or a bare &: SwiftSoup.parseXML
written_for_release: 2.15.1
```

## Minimal example

```text
let keep = OutputSettings().prettyPrint(pretty: false)
let safe = try SwiftSoup.clean(untrusted, "https://example.com/", Whitelist.basic(), keep)
let page = try SwiftSoup.parse(html, "https://example.com/page", Parser.htmlParser())
let links = try page.select("a[href]").array().map { try $0.absUrl("href") }
```
