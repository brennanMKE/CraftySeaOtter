# `go-chi/chi`

Card `2121e91f0ebcb1be847fb9629ed0197f7d88916f62cbe3007ca648d154449ec9`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: chi
summary: lightweight, idiomatic and composable router for building Go HTTP services
status: active
license: MIT
repo: https://github.com/go-chi/chi
docs:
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
  - routing
  - http-server
```

## Release

```text
commit: 3a33ba578e0dd93444e0ff386cc26e665d92e31e
date: 2026-10-14T13:20:54Z
notes_url: https://github.com/go-chi/chi/releases/tag/v5.5.0
previous:
  -
    commit: 7f9b7448f51d28804fac98c0a17bc2a7cec1079f
    date: 2026-10-12T11:22:50Z
    tag: v5.4.0
  -
    commit: 38939062c5df4d3e8814aad1a488983112627ced
    date: 2026-08-20T10:04:47Z
    tag: v5.3.2
  -
    commit: 8b258c7bb28f97a5f2a856ff7ef962578fec9215
    date: 2026-07-06T14:32:43Z
    tag: v5.3.1
  -
    commit: 3b171578ca44dfd75ca3c5cbddc7b44c600a7b49
    date: 2026-05-22T15:46:30Z
    tag: v5.3.0
  -
    commit: 05f1ef7bb50b8a8cb33a9dd3ba1c5b94bff0f723
    date: 2026-02-05T11:17:56Z
    tag: v5.2.5
tag: v5.5.0
```

## Install

```text
-
  command: go get github.com/go-chi/chi/v5@v5.5.0
  ecosystem: go
  module: github.com/go-chi/chi/v5
```

## Guidance

```text
avoid_when:
  - A few routes: http.ServeMux matches methods and wildcards, as in GET /files/{name}, and always decodes them
pitfalls:
  - middleware.RealIP is deprecated: it takes the address from headers that any client can send, and overwrites RemoteAddr. Use ClientIPFromXFF with your proxy's prefixes, and read middleware.GetClientIP(r.Context())
  - URLParam returns a%20b decoded, but a path that also has an encoded slash stays encoded as a whole (a%20b%2Fc). Call url.PathUnescape only when r.URL.RawPath is not empty, or put such values in the query
  - middleware.Timeout only ends the request's context. A handler that ignores it goes on and still answers 200. Pass r.Context() to every slow call
  - Mount and Route leave the prefix in r.URL.Path. Wrap http.FileServer with http.StripPrefix
source: evaluator
use_when:
  - Many routes with middleware per group on net/http handlers
written_for_release: v5.5.0
```
