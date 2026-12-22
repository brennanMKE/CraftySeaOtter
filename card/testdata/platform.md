# `platform:apple/cryptokit`

Card `0c3beaf7892e07206ed7e02f7903976846966a89093b93538b638976541e5e7a`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: CryptoKit
summary: Hashing, HMAC, symmetric encryption, key agreement and signing, backed by the Secure Enclave where available.
kind: platform
status: active
vendor: apple
docs_url: https://developer.apple.com/documentation/cryptokit
```

## Classification

```text
tags:
  lang:
    - swift
  platform:
    - macos
    - ios
keywords:
  - crypto
  - hashing
  - signing
```

## Use

```text
-
  import: import CryptoKit
  lang: swift
```

## Availability

```text
availability:
  ios:
    introduced: 13.0
  macos:
    introduced: 10.15
source_index:
  name: apple-docs
  observed_at: 2026-12-19T03:00:00Z
```

## Guidance

```text
alternatives:
  - swift-crypto, which has the same interface on Linux
avoid_when:
  - The same code must run on Linux
source: evaluator
use_when:
  - An Apple-only app hashes, signs or encrypts
```
