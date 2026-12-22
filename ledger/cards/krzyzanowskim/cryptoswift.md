# `krzyzanowskim/cryptoswift`

Card `b8deeae12d603a67ce9cf46ea679f5a6e9b8ed21e2b93d460be2ddcfe9638ca2`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: CryptoSwift
summary: CryptoSwift is a growing collection of standard and secure cryptographic algorithms implemented in Swift
status: active
repo: https://github.com/krzyzanowskim/CryptoSwift
docs:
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
  - hashing
  - encryption
```

## Release

```text
commit: f2a627b84c1ff96f21ac2fcb623ab36142dd5512
date: 2026-04-22T18:52:10Z
notes_url: https://github.com/krzyzanowskim/CryptoSwift/releases/tag/1.10.0
previous:
  -
    commit: e45a26384239e028ec87fbcc788f513b67e10d8f
    date: 2025-07-10T07:15:47Z
    tag: 1.9.0
  -
    commit: 132f5b209cd0251067f29cdb59c97d9f8a63252a
    date: 2025-06-26T22:47:02Z
    tag: 1.8.5
  -
    commit: 729e01bc9b9dab466ac85f21fb9ee2bc1c61b258
    date: 2024-12-23T12:25:52Z
    tag: 1.8.4
  -
    commit: 678d442c6f7828def400a70ae15968aef67ef52d
    date: 2024-08-05T17:13:05Z
    tag: 1.8.3
  -
    commit: c9c3df6ab812de32bae61fc0cd1bf6d45170ebf0
    date: 2024-04-11T20:09:20Z
    tag: 1.8.2
tag: 1.10.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/krzyzanowskim/CryptoSwift --from 1.10.0
  ecosystem: swift
```

## Guidance

```text
alternatives:
  - platform:apple/cryptokit on Apple platforms, apple/swift-crypto for code that also runs on Linux
  - To read AES-GCM data made here with mode: .combined, split off the last 16 bytes as the tag and use CryptoKit's AES.GCM
avoid_when:
  - New encryption, hashing or signing on Apple platforms: platform:apple/cryptokit is in the system and authenticates data by default
  - Hashing much data in debug builds: SHA-256 of 1 MB took over 20 times as long as with CryptoKit
pitfalls:
  - AES(key: String, iv: String) is CBC without authentication: with one changed byte "pay 100" decrypted to "pay 900" and no error. Use GCM
  - Strings are used as raw bytes. A 16-byte key in Base64 is taken as another, 24-byte key without an error. Decode it first, and derive keys from passphrases with a salt
  - GCM's default mode is .detached: the output has no tag, and without gcm.authenticationTag it can never be decrypted. Pass mode: .combined
  - HMAC(key:) uses MD5 when you give no variant. Pass variant: .sha2(.sha256)
  - PBKDF2 does 4096 iterations by default, far too few for passwords. Pass at least 600,000 for SHA-256
source: evaluator
use_when:
  - An existing format needs an algorithm that CryptoKit and swift-crypto lack
written_for_release: 1.10.0
```
