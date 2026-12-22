# `go-gorm/gorm`

Card `50e901f43635c26ac38f4b8f394adc67f9421d827791bf7f1833485a41c55abd`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: gorm
summary: The fantastic ORM library for Golang, aims to be developer friendly
status: active
license: MIT
repo: https://github.com/go-gorm/gorm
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
  - orm
  - sql
```

## Release

```text
commit: 1d6ce99528060be18a42be09aca8d39efcb47f28
date: 2026-06-25T07:21:23Z
notes_url: https://github.com/go-gorm/gorm/releases/tag/v1.31.2
previous:
  -
    commit: eabca1fa13dcf0acdd7d467300c4bd0414b1e0a2
    date: 2025-11-02T14:12:23Z
    tag: v1.31.1
  -
    commit: b289563d54de23e742e2a4cba9d77af01f641b0f
    date: 2025-09-12T06:51:58Z
    tag: v1.31.0
  -
    commit: 688e8ea00a232bd661c08d3d3ba22750c3b3d95e
    date: 2025-09-08T11:22:17Z
    tag: v1.30.5
  -
    commit: 1901911908ffe2ecafb4d7435f3859f3fcad2e73
    date: 2025-09-08T09:22:31Z
    tag: v1.30.4
  -
    commit: 38404259fe7935212fc14156989e3de381a2d3f7
    date: 2025-09-04T13:16:17Z
    tag: v1.30.3
tag: v1.31.2
```

## Install

```text
-
  command: go get gorm.io/gorm@v1.31.2
  ecosystem: go
  module: gorm.io/gorm
```

## Guidance

```text
alternatives:
  - sqlc-dev/sqlc, or jackc/pgx for PostgreSQL, when you would rather write the SQL
pitfalls:
  - Struct conditions leave out zero fields: Where(&User{Token: ""}).First(&u) finds the first user. Use Where("token = ?", token) or a map for anything from a request
  - A string as inline condition is SQL: First(&u, id) or Delete(&User{}, id) with id "1 = 1" matches every row. Parse ids to numbers, or write First(&u, "id = ?", id)
  - Updates with a struct skips zero values, so nothing can be set to 0, false or empty. Use a map, or Select the columns first
  - Create replaces false or 0 by the column's default tag. Use a pointer field, or leave the default tag out
  - A *gorm.DB with conditions keeps collecting them when reused, so a second query also has the first one's filters. End the shared part with Session(&gorm.Session{})
source: evaluator
written_for_release: v1.31.2
```
