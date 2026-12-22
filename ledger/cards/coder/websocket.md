# `coder/websocket`

Card `5f92d0c5cfa3e0595a0b9c707a69a56ca191cbaf5fbf68eee399722d3e896d45`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: websocket
summary: Minimal and idiomatic WebSocket library for Go
status: active
license: ISC
repo: https://github.com/coder/websocket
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
  - websockets
```

## Release

```text
commit: a3ffca62f6219180c2a75ec8dd1dd2b051df3d05
date: 2026-12-18T09:55:17Z
notes_url: https://github.com/coder/websocket/releases/tag/v1.8.17
previous:
  -
    commit: 701ae34a08c02036058cab592f104d5891c7e696
    date: 2026-12-07T10:55:39Z
    tag: v1.8.16
  -
    commit: 9c8faadccd1b679e811a79ce506f8a10237251ad
    date: 2026-06-15T03:38:49Z
    tag: v1.8.15
  -
    commit: 7d7c644330e727379c3e33fddc154ac208b925f3
    date: 2025-09-06T08:47:51Z
    tag: v1.8.14
  -
    commit: 64d7449933124ed1f0d779c477a9e9145bbdac38
    date: 2025-03-14T14:59:36Z
    tag: v1.8.13
  -
    commit: e4379472fe1dfe70032ecc68fec08b1b3a8fc996
    date: 2024-08-09T19:09:58Z
    tag: v1.8.12
tag: v1.8.17
```

## Install

```text
-
  command: go get github.com/coder/websocket@v1.8.17
  ecosystem: go
```

## Guidance

```text
avoid_when:
  - Only the server sends: server-sent events over net/http are simpler
pitfalls:
  - Accept refuses browsers from other hosts. Don't answer that with InsecureSkipVerify, which lets any site connect with the visitor's cookies. List OriginPatterns
  - An origin pattern matches the host with its port: localhost does not match localhost:5173, but localhost:* does. *example.com also matches evilexample.com; write *.example.com
  - When the context given to Read ends, the connection is closed, so a short timeout for polling breaks it. Read in one goroutine with a long-lived context and pass messages on by channel
  - A message over 32768 bytes closes the connection. Set a larger limit with SetReadLimit, not -1 for clients you don't trust
  - Ping waits forever, and a closed peer goes unnoticed, unless something reads. In a handler that only writes, call ctx = c.CloseRead(ctx) and stop when ctx ends
source: evaluator
use_when:
  - WebSocket servers and clients on net/http
written_for_release: v1.8.17
```
