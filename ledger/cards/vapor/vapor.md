# `vapor/vapor`

Card `4720ef760131a6dc054bbb68d6147e66fa3863b236c71db9d2173056d6b6cd3d`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: vapor
summary: 💧 A server-side Swift HTTP web framework.
status: active
license: MIT
repo: https://github.com/vapor/vapor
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
  - http-server
  - routing
```

## Release

```text
commit: cf69b535b3d5ba6c50920d9470d304cfac409899
date: 2026-11-17T12:36:42Z
notes_url: https://github.com/vapor/vapor/releases/tag/4.122.4
previous:
  -
    commit: 48852309b11230e62a89b41a9c578c93f4d2d916
    date: 2026-10-21T16:52:02Z
    tag: 4.122.3
  -
    commit: 33e61d0a02a9ddc9f025f8398a0dc24774f6cbe1
    date: 2026-09-17T10:04:26Z
    tag: 4.122.2
  -
    commit: 6f8091db7f159f966e028fbbc928cdcfa8597d59
    date: 2026-08-25T16:42:26Z
    tag: 4.122.1
  -
    commit: 748ae8432a33e0965bbf0351fedd4e915e7f460c
    date: 2026-07-01T21:45:49Z
    tag: 4.122.0
  -
    commit: cfd8f434843ac7850e2d97f46c1aa5ddb906cf1c
    date: 2026-04-10T17:17:16Z
    tag: 4.121.4
tag: 4.122.4
```

## Install

```text
-
  command: swift package add-dependency https://github.com/vapor/vapor --from 4.122.4
  ecosystem: swift
```

## Guidance

```text
pitfalls:
  - The default session cookie has neither Secure nor HttpOnly. Set app.sessions.configuration
  - content.decode doesn't run a type's validations. Call MyType.validate(content: request) first
  - CORSMiddleware() allows every origin. Give it allowedOrigin: .any([...]) and add it with at: .beginning; at the end, error responses lack its headers and a browser app can't read a 401
  - request.peerAddress believes X-Forwarded-For from any client. For rate limits use remoteAddress, or peerAddress only behind a proxy that overwrites the header
  - Bodies over 16 KB are refused with 413. Raise it for one route with body: .collect(maxSize:). Bcrypt ignores what follows the first 72 bytes of a password: limit the length
source: evaluator
use_when:
  - A web server or API in Swift with routing, sessions, validation and password hashing in one framework
written_for_release: 4.122.4
```

## Minimal example

```text
app.sessions.configuration = .init(cookieName: "sid") {
    .init(string: $0.string, maxAge: 604_800, isSecure: true, isHTTPOnly: true, sameSite: .lax)
}
app.middleware.use(app.sessions.middleware)
app.post("signup") { request in
    try SignUp.validate(content: request)
    return try request.content.decode(SignUp.self)
}
```
