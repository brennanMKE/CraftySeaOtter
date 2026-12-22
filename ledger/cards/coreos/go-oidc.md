# `coreos/go-oidc`

Card `83cf5dbc967e435748d528e0019fb75d65345bbe607b9b1092409089abfc6f6d`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: go-oidc
summary: A Go OpenID Connect client.
status: active
license: Apache-2.0
repo: https://github.com/coreos/go-oidc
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
  - oidc
```

## Release

```text
commit: 6b5e2102c9c183910b7647644a6a8c9780a42fc7
date: 2026-12-03T17:44:17Z
notes_url: https://github.com/coreos/go-oidc/releases/tag/v3.22.0
previous:
  -
    commit: c914bd380327a5a3a81403774d1a5d5b73772ce7
    date: 2026-09-01T23:04:59Z
    tag: v3.21.0
  -
    commit: 75dfa5c0626c48e0ad8b761fdd9e1dc51cb8498a
    date: 2026-07-08T18:25:55Z
    tag: v3.20.0
  -
    commit: 4204f0b2b0f903070de5f51a459fe5e23faca113
    date: 2026-06-17T22:33:02Z
    tag: v3.19.0
  -
    commit: da6b3bfca8af72414ee0e6e8746585ff5d206003
    date: 2026-04-08T03:21:32Z
    tag: v3.18.0
  -
    commit: 35b8e031bcac7fed73b96b09d42e6e233a6e6562
    date: 2025-11-21T03:33:47Z
    tag: v3.17.0
tag: v3.22.0
```

## Install

```text
-
  command: go get github.com/coreos/go-oidc/v3@v3.22.0
  ecosystem: go
  module: github.com/coreos/go-oidc/v3
```

## Guidance

```text
avoid_when:
  - Running a provider yourself: zitadel/oidc has the server side
pitfalls:
  - Verify checks signature, issuer, audience and expiry but not the nonce. Send oidc.Nonce(n) with AuthCodeURL, keep n in the browser's session and compare it with IDToken.Nonce
  - Verify accepts a token whose email_verified is false. Identify accounts by Issuer and Subject, and match an existing account by email only when email_verified is true
  - UserInfo does not compare its answer with the ID token. Refuse it when UserInfo.Subject differs from IDToken.Subject
source: evaluator
use_when:
  - Signing people in with an OpenID Connect provider, together with golang/oauth2
written_for_release: v3.22.0
```
