# `redis/go-redis`

Card `9c4ec5c16cee4e5bb1dd39ce1ef3594989578d1791ed65fed5804fc81d080a78`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: go-redis
summary: Redis Go client
status: active
license: BSD-2-Clause
repo: https://github.com/redis/go-redis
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
  - key-value
  - cache
```

## Release

```text
commit: c05142b97cd6a9b06b634149820e8e14837f619d
date: 2026-11-27T13:53:16Z
notes_url: https://github.com/redis/go-redis/releases/tag/v9.24.1
previous:
  -
    commit: d7001b83dd4336c547cfa5163443ad9a36d5a284
    date: 2026-11-24T11:50:39Z
    tag: v9.24.0
  -
    commit: 6f2b2639e563b11709e06f42bc0addbfb5a1abb6
    date: 2026-10-05T14:54:17Z
    tag: v9.23.0
  -
    commit: c7f59a2a950eb5131cc27bfff716d6d3382e4490
    date: 2026-08-03T17:43:00Z
    tag: v9.22.0
  -
    commit: 1551837b70beda914156d1a922d2e663c21bb0e6
    date: 2026-06-22T07:42:44Z
    tag: v9.21.0
  -
    commit: a13416bf1c0556075b843dd0a9cb6db3b3cf2789
    date: 2026-06-11T09:08:57Z
    tag: v9.20.1
tag: v9.24.1
```

## Install

```text
-
  command: go get github.com/redis/go-redis/v9@v9.24.1
  ecosystem: go
  module: github.com/redis/go-redis/v9
```

## Guidance

```text
pitfalls:
  - A context deadline does not stop a command that waits for the server: ReadTimeout does (5 seconds, and up to 3 retries). Set ContextTimeoutEnabled: true in Options
  - Exec and Pipelined return redis.Nil when any Get in the pipeline finds no key, although the other commands ran. Treat redis.Nil as success there and check each command's Err
  - HGetAll on a missing key returns an empty map and no error, and Scan then leaves the struct empty. Check len(result) == 0; redis.Nil never comes
  - Releasing a SetNX lock with Del removes somebody else's lock once yours has run out. Store a random value and delete with a script that compares it first
  - An expiry of 60 means 60 nanoseconds and is raised to 1 ms, so the key is gone at once. Write 60*time.Second
source: evaluator
written_for_release: v9.24.1
```
