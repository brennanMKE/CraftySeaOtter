# `apple/swift-crypto`

Card `7df6e3bf8d9775975dd498b2bc6accc2b9e6780627741cda14a6c473f7be9c88`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: swift-crypto
summary: Open-source implementation of a substantial portion of the API of Apple CryptoKit suitable for use on all Swift supported platforms.
status: active
license: Apache-2.0
repo: https://github.com/apple/swift-crypto
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - assembly
    - c++
    - c
    - swift
  platform:
    - ios
    - ipados
    - macos
    - tvos
    - visionos
    - watchos
keywords:
  - hashing
  - signing
  - encryption
```

## Release

```text
commit: df01f95c89b1e93435419ed15ffd51c9d98293db
date: 2026-12-17T13:51:26Z
notes_url: https://github.com/apple/swift-crypto/releases/tag/5.4.0
previous:
  -
    commit: c6588776c40292b7f35e58d98dd38366e5585a04
    date: 2026-12-16T09:23:50Z
    tag: 5.3.0
  -
    commit: b0b1963823fe828065ef49c09c8c9489f43cf7be
    date: 2026-11-24T10:07:07Z
    tag: 5.2.0
  -
    commit: 3280a5f72874d2f73bf25551bbb64f524c76d834
    date: 2026-11-19T14:56:31Z
    tag: 5.1.2
  -
    commit: f8fad2f95ad67b45f6340c0960e2396094d67e07
    date: 2026-11-03T13:20:47Z
    tag: 5.1.1
  -
    commit: 6ff0a3b1471d22b4a9ce133218c42d8854f182d7
    date: 2026-11-02T09:35:56Z
    tag: 5.1.0
tag: 5.4.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/apple/swift-crypto --from 5.4.0
  ecosystem: swift
```

## Guidance

```text
alternatives:
  - platform:apple/cryptokit
avoid_when:
  - The app only runs on Apple platforms and doesn't need CryptoExtras: import CryptoKit. There, Crypto's types are CryptoKit's
pitfalls:
  - signature(for: Data(digest)) hashes a second time, so the signature isn't valid for the message. Pass the message itself, or the digest value unchanged
  - ECDSA signatures have two forms: rawRepresentation (64 bytes for P-256) and derRepresentation (ASN.1). Reading one as the other throws. JWT needs the raw form, OpenSSL and X.509 the DER form
  - KDF.Insecure.PBKDF2.deriveKey throws for fewer than 210,000 rounds. To read old data with fewer, use its unsafeUncheckedRounds: variant
  - A digest printed as text starts with "SHA256 digest: ". For hex, map each byte with %02x
source: evaluator
use_when:
  - Code that must also run on Linux and wants CryptoKit's API
  - Deriving a key from a passphrase with PBKDF2 or scrypt, or RSA: these are in the CryptoExtras product
written_for_release: 5.4.0
```

## Minimal example

```text
import Crypto
import CryptoExtras
let key = try KDF.Scrypt.deriveKey(from: Data(passphrase.utf8), salt: salt, outputByteCount: 32, rounds: 131_072, blockSize: 8, parallelism: 1)
let sealed = try AES.GCM.seal(data, using: key).combined!
```
