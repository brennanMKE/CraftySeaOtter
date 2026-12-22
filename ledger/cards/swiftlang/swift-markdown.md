# `swiftlang/swift-markdown`

Card `8bb80cf6bdb224be3b2415fd5023ededdf48e1f190a4b177e1b39e3fea2a362a`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: swift-markdown
summary: A Swift package for parsing, building, editing, and analyzing Markdown documents.
status: active
license: Apache-2.0
repo: https://github.com/swiftlang/swift-markdown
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
  - markdown
  - parsing
```

## Release

```text
commit: 25cb61d3482054b09ae76ca4f281b1bfe7fe5a43
date: 2026-09-21T16:15:54Z
notes_url: https://github.com/swiftlang/swift-markdown/releases/tag/0.9.0
previous:
  -
    commit: 3c6f9523da3a1ec2fd829673e472d95b8097a3b8
    date: 2026-05-07T16:20:14Z
    tag: 0.8.0
  -
    commit: 7d9a5ce307528578dfa777d505496bd5f544ad94
    date: 2025-10-09T18:07:20Z
    tag: 0.7.3
  -
    commit: 6151fbf2be23b24318cf88617dad5f633820d387
    date: 2025-10-03T19:21:42Z
    tag: 0.7.2
  -
    commit: d8cf111c276ed18cff82d3cad563d2ca5903b982
    date: 2025-09-17T14:50:39Z
    tag: 0.7.1
  -
    commit: 704a1218d0e3b5b85a884f1153a065eef7e8d4c2
    date: 2025-09-16T19:06:54Z
    tag: 0.7.0
tag: 0.9.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/swiftlang/swift-markdown --from 0.9.0
  ecosystem: swift
```

## Guidance

```text
avoid_when:
  - Only showing inline Markdown in an app: Foundation's AttributedString(markdown:) reads it without a package
pitfalls:
  - HTMLFormatter in 0.9.0 doesn't escape text or code: `<b>` in backticks starts bold text and &lt; comes out as <. Escape Text, InlineCode and CodeBlock in a MarkupRewriter before formatting
  - HTMLFormatter passes raw HTML and javascript: links through, as Markdown allows. For Markdown from other people, clean the output, for example with SwiftSoup.clean, after escaping as above
  - Document(parsing:) turns straight quotes into curly ones and -- into a dash. Pass options: [.disableSmartOpts] when the text must stay as written
source: evaluator
use_when:
  - Reading or changing the structure of Markdown: headings, links, tables, code blocks
written_for_release: 0.9.0
```

## Minimal example

```text
// With scinfu/swiftsoup, for Markdown from other people
struct Escape: MarkupRewriter {
    mutating func visitText(_ t: Markdown.Text) -> Markup? { Markdown.Text(Entities.escape(t.string)) }
    mutating func visitInlineCode(_ c: InlineCode) -> Markup? { InlineCode(Entities.escape(c.code)) }
    mutating func visitCodeBlock(_ c: CodeBlock) -> Markup? { CodeBlock(language: c.language, Entities.escape(c.code)) }
}
var escape = Escape()
let html = HTMLFormatter.format(escape.visit(Markdown.Document(parsing: source))!)
let safe = try SwiftSoup.clean(html, "", Whitelist.relaxed(), OutputSettings().prettyPrint(pretty: false))
```
