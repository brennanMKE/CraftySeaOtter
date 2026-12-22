# `go-webauthn/webauthn`

Card `01d104bc03e5999dab8fbbd401c9b70b95689d3d37a2b8b0cfc643ae1735c2b8`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: webauthn
summary: FIDO2 Conformant WebAuthn and Passkey backend library for golang
status: active
license: BSD-3-Clause
repo: https://github.com/go-webauthn/webauthn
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
  - passkeys
```

## Release

```text
commit: a4c6fc6a4399bcd1ba982c116189f1598d9d5eec
date: 2026-09-19T12:33:42Z
notes_url: https://github.com/go-webauthn/webauthn/releases/tag/v0.18.2
previous:
  -
    commit: 11e925ab0e9ec0b8395b0251f6ec27e91be32530
    date: 2026-09-10T04:15:49Z
    tag: v0.18.1
  -
    commit: 109da347ecc31c32290dfdfe7f4fe7e0c8848f09
    date: 2026-08-27T12:44:02Z
    tag: v0.18.0
  -
    commit: bc5e90d68ad5afd2a8aeef1a7af80f493c14526b
    date: 2026-05-22T12:32:17Z
    tag: v0.17.4
  -
    commit: ff07f7c06fa7b722ee95b27037062c70c890ed8a
    date: 2026-05-09T08:04:42Z
    tag: v0.17.3
  -
    commit: 1cdfb450d95751709d6138bbac0c423cfd386223
    date: 2026-05-03T12:00:57Z
    tag: v0.17.2
tag: v0.18.2
```

## Install

```text
-
  command: go get github.com/go-webauthn/webauthn@v0.18.2
  ecosystem: go
```

## Guidance

```text
pitfalls:
  - Finishing a login does not end the session data: the same signed answer verifies again. Keep SessionData on the server and delete it before verifying
  - SessionData.Expires is zero by default, so an old challenge stays valid. Set Timeouts.Login and Timeouts.Registration in Config with Enforce: true
  - Store the whole Credential, for example as JSON, not only id, public key and count. With Flags missing, every login with a synced passkey fails on the Backup Eligible flag
  - A sign count that goes back is no error; only Authenticator.CloneWarning on the returned Credential is set. Check it, and save the returned Credential after each login, or it never triggers
  - By default a touch without PIN or biometrics passes. Where the passkey is the only factor, set UserVerification to protocol.VerificationRequired
  - Changed in v0.18: RegistrationOption and LoginOption functions return an error, and WithExtensions takes options such as WithExtensionCredProps() instead of a map. An IP address as RPID is refused; use localhost in development
source: evaluator
use_when:
  - Passkey or security key sign-in on your own server
written_for_release: v0.18.2
```
