# `yuin/goldmark`

Card `f40de6089c32e79d0064f9896724dde5da9fa1363624dee51f6819913d48e018`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: goldmark
summary: :trophy: The Golden Swiss Army Knife for markdown processing. 100% CommonMark compliant, AST w/ CST, Extensible, Fast, CJK-friendly.
status: active
license: MIT
repo: https://github.com/yuin/goldmark
docs:
  agents: AGENTS.md
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - go
  platform:
    - linux
    - macos
    - windows
keywords:
  - markdown
  - parsing
```

## Release

```text
commit: f882e9566eae7e6a4919d028eefe8a1c676d626f
date: 2026-12-21T08:22:34Z
notes_url: https://github.com/yuin/goldmark/releases/tag/v2.2.1
previous:
  -
    commit: 988c1c991c2ba6a745fba04403eec5ad45559d31
    date: 2026-12-15T10:39:25Z
    tag: v2.2.0
  -
    commit: c40a6e60696c6c66d20943a9189c70705f7ad2c3
    date: 2026-12-09T06:24:26Z
    tag: v2.1.17
  -
    commit: c3f939122ba4dd6f80e05043ad195b82e77fcb41
    date: 2026-11-11T06:57:55Z
    tag: v2.1.16
  -
    commit: 15a0e5c2778a6947fc34877c0ac25aa89051ca06
    date: 2026-11-02T17:22:36Z
    tag: v2.1.15
  -
    commit: a66ccffbec1149098399aece94753f604a3bd089
    date: 2026-11-02T14:11:38Z
    tag: v2.1.14
tag: v2.2.1
```

## Install

```text
-
  command: go get github.com/yuin/goldmark/v2@v2.2.1
  ecosystem: go
  module: github.com/yuin/goldmark/v2
```

## Guidance

```text
pitfalls:
  - v2 has no goldmark.New or goldmark.Convert. Make a parser and a renderer, as in the example. Extensions made for v1 don't fit
  - Each extension has two halves. With only the parser half, a table renders as its bare text run together, without an error; with only the renderer half, it stays Markdown. Add both
  - html.WithUnsafe also lets scripts, event handlers and javascript: links through. For text from users leave it off, or sanitize the resulting HTML
  - parser.WithAttribute lets the author set style, class and id on headings, enough to cover the page. Leave it off for text from users
  - Images from any host stay in the safe default, so a reader's browser contacts them. Restrict them with a Content-Security-Policy where that matters
source: evaluator
use_when:
  - Rendering Markdown to HTML, also from users: the default drops raw HTML and javascript: links
written_for_release: v2.2.1
```

## Minimal example

```text
p := parser.New(parser.WithExtensions(extension.NewGFMParser()))
r := html.New(html.WithExtensions(extension.NewGFMHTMLRenderer()))
err := r.Render(&buf, src, p.Parse(src)) // packages below github.com/yuin/goldmark/v2: parser, renderer/html, extension
```
