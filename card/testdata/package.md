# `kolonnade/portiko`

Card `642489a53cfb51618e984909f2973e2ecd2c527a89b8708689ce82a697d0db41`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: Portiko
summary: Passkey (WebAuthn) sign-in with an OIDC provider for Go web apps.
status: active
license: MIT
repo: https://github.com/Kolonnade/Portiko
docs:
  agents: AGENTS.md
  readme: README.md
maintainers:
  -
    contact: GitHub issues
    name: Kolonnade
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
  runtime:
    - server
keywords:
  - auth
  - passkeys
  - oidc
pairs_with_cards:
  - kolonnade/poikile
  - kolonnade/kampanile
```

## Release

```text
commit: 0123456789abcdef0123456789abcdef01234567
date: 2026-12-01T00:00:00Z
notes_url: https://github.com/Kolonnade/Portiko/releases/tag/v1.5.0
previous:
  -
    commit: 89abcdef0123456789abcdef0123456789abcdef
    date: 2026-11-02T10:30:00Z
    tag: v1.4.2
tag: v1.5.0
```

## Install

```text
-
  command: go get github.com/Kolonnade/Portiko@v1.5.0
  ecosystem: go
```

## Guidance

```text
alternatives:
  - A hosted identity provider
avoid_when:
  - The app has no server
integration:
  config:
    - OIDC_ISSUER: issuer URL, such as https://auth.example.com
  endpoints:
    - /authorize
    - /token
pitfalls:
  - Passkeys need HTTPS outside localhost
source: repo
use_when:
  - A Go web app needs passwordless sign-in
  - Names like Zoë & <b>René</b> must survive hashing
written_for_release: v1.2.0
```

## Minimal example

````text
```go
p := portiko.New("https://auth.example.com")
	http.Handle("/", p)
```
````
