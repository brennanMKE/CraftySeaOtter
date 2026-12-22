# `golang/oauth2`

Card `e29c01e7852af3ca5126483f2aa775bbd4418e798286ee1cb42550b5e92469e8`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: oauth2
summary: Go OAuth2
status: active
license: BSD-3-Clause
repo: https://github.com/golang/oauth2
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
  - oauth
```

## Release

```text
commit: 0f01e8215572819016fac21b005f5f32ba407798
date: 2026-11-06T19:56:45Z
previous:
  -
    commit: c624b89dadc3221560b7345c090bbe69e90808ee
    date: 2026-08-25T21:41:43Z
    tag: v0.37.0
  -
    commit: 4d954e69a88d9e1ccb8439f8d5b6cbef230c4ef9
    date: 2026-02-11T19:14:10Z
    tag: v0.36.0
  -
    commit: 89ff2e1ac388c1a234a687cb2735341cde3f7122
    date: 2026-01-12T19:50:33Z
    tag: v0.35.0
  -
    commit: acc38155b7f6f36aefcb58faff6f36d314dd915c
    date: 2025-12-01T17:43:47Z
    tag: v0.34.0
  -
    commit: f28b0b5467dda26d56f1240381158f7c334654d1
    date: 2025-10-23T14:32:39Z
    tag: v0.33.0
tag: v0.38.0
```

## Install

```text
-
  command: go get golang.org/x/oauth2@v0.38.0
  ecosystem: go
  module: golang.org/x/oauth2
```

## Guidance

```text
avoid_when:
  - Signing people in with OpenID Connect on its own: Exchange passes id_token on unchecked. Verify it with coreos/go-oidc
pitfalls:
  - Clients from Config.Client and NewClient add the token to every request, also after a redirect to another host, where net/http alone drops the header. Set CheckRedirect to stop when the host changes
  - Config.Client and TokenSource refresh with the context they were made with. With r.Context(), refreshes fail with context canceled once that request ends. Use a long-lived context for clients you keep
  - Refreshed tokens stay in memory. When the provider replaces refresh tokens, the stored one stops working. Call Token() on the source after use and save it when RefreshToken or AccessToken changed
  - PKCE needs both calls: S256ChallengeOption(v) in AuthCodeURL and VerifierOption(v) in Exchange. Nothing reports a missing half. Make a new GenerateVerifier for each sign-in
source: evaluator
use_when:
  - Calling an API with OAuth 2.0 access tokens that need refreshing
written_for_release: v0.38.0
```
