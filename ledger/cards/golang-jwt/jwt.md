# `golang-jwt/jwt`

Card `74cd31ed18f323bcc3828eb6c1ca9a04f5e8253316a8eba518cf1c77aaf7d44b`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: jwt
summary: Go implementation of JSON Web Tokens (JWT).
status: active
license: MIT
repo: https://github.com/golang-jwt/jwt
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
  - jwt
```

## Release

```text
commit: 2f702c793f349547eac16f36d8827195c4ba142e
date: 2026-11-30T14:15:59Z
notes_url: https://github.com/golang-jwt/jwt/releases/tag/v5.4.0
previous:
  -
    commit: 7ceae619e739dc8a7bf577214aa8ebf26668e9db
    date: 2026-01-28T19:59:47Z
    tag: v5.3.1
  -
    commit: e9547a11aa603c52a31e315cdcaa71d0f25b921a
    date: 2025-07-30T13:05:01Z
    tag: v5.3.0
  -
    commit: d83e545cee83663ad15137c8615900a60447baad
    date: 2025-07-15T10:23:40Z
    tag: v5.2.3
  -
    commit: 0951d184286dece21f73c85673fd308786ffe9c3
    date: 2025-03-21T20:51:15Z
    tag: v5.2.2
  -
    commit: 80dccb9209ebe7b503c067dc830fcbd4aa2e74eb
    date: 2024-03-05T02:02:54Z
    tag: v5.2.1
tag: v5.4.0
```

## Install

```text
-
  command: go get github.com/golang-jwt/jwt/v5@v5.4.0
  ecosystem: go
  module: github.com/golang-jwt/jwt/v5
```

## Guidance

```text
avoid_when:
  - Verifying ID tokens from an OpenID Connect provider: coreos/go-oidc also finds the provider's keys and checks issuer and audience
pitfalls:
  - Custom claims checks written for v4 as Valid() error still compile, but v5 never calls them. Name the method Validate; exp, nbf and the parser's options are still checked beside it
  - WithIssuer("") and WithAudience with no values turn the check off without an error, so an unset setting accepts tokens from any issuer or for any audience. Refuse to start when they are empty
  - A token without exp is accepted and never expires. Pass WithExpirationRequired
  - errors.Is(err, jwt.ErrTokenExpired) can be true while the audience or issuer is wrong too. Before refreshing on that error, check that it matches no other claim error, such as ErrTokenInvalidAudience
  - MapClaims holds numbers as float64, so integer ids above 2^53 change. Decode into a struct with an int64 field
source: evaluator
use_when:
  - Signing and verifying your own access or session tokens with a key you hold
written_for_release: v5.4.0
```

## Minimal example

```text
parser := jwt.NewParser(jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("me"), jwt.WithAudience("api"), jwt.WithExpirationRequired())
_, err := parser.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return key, nil })
```
