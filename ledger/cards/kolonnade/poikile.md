# `kolonnade/poikile`

Card `a7bbd793228c545ffa06295976eb4707148be2bdb53081e568703e26a22d64f2`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: Poikile
summary: Private photo and file storage on S3-compatible backends for Go apps, served through the app's own authorization from an in-memory cache.
status: active
license: MIT
repo: https://github.com/Kolonnade/Poikile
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
  runtime:
    - server
keywords:
  - storage
```

## Release

```text
commit: 8ec82da8cf8be9eed96baaf1fc67ceaa204086e3
date: 2026-12-22T03:13:42Z
previous:
  -
    commit: 9045556303c6cfa494a13de609abb0e5b2bc9e20
    date: 2026-12-20T06:56:55Z
    tag: v0.1.0
tag: v0.2.0
```

## Install

```text
-
  command: go get github.com/Kolonnade/Poikile@v0.2.0
  ecosystem: go
```

## Guidance

```text
avoid_when:
  - The app is not written in Go; this is a library, not a service
  - The app needs to list a bucket; no provider can, so the app's database must hold every key
  - The API must be stable; while the version is 0.x a minor release may change it
integration:
  config:
    - s3.FromStatic(endpoint, accessKey, secretKey, s3.Options): a provider for an S3-compatible server such as a local MinIO
    - s3.Options.AllowUnsupported: only for local servers that lack some S3 features; leave it off on AWS
    - IAM: the runtime role needs s3:PutObject, s3:GetObject, s3:DeleteObject and s3:DeleteObjectVersion, never s3:ListBucket
    - Resolver: the app's own answer to who may read an asset; serve calls it before the cache
pitfalls:
  - Put overwrites a key; use Create for keys that must never change
  - SHA256 is empty for objects written before v0.2.0 and for uploads sent straight to S3
  - S3 uploads are pre-signed POSTs and the fs provider signs PUTs; send what upload.Target.Method says
  - Public assets need a second bucket; never switch a bucket between private and public
  - AWS blocks public bucket policies for the whole account by default, which stops a public bucket until it is turned off
  - Delete through serve.Delete, so that every cache tier drops the object first
  - HEIF images need libheif and the heif build tag
source: evaluator
use_when:
  - A Go app stores users' photos or files on S3 or a compatible service, and must authorize every private read itself
  - Uploads go straight from the client to storage, limited by size and type with a pre-signed request
  - Uploaded images need display sizes with private metadata removed
  - Objects need create-only writes and a checked SHA-256, for example to store them by content hash
written_for_release: v0.2.0
```

## Minimal example

```text
sum := sha256.Sum256(data)
h := hex.EncodeToString(sum[:])
err := p.Create(ctx, bucket, "cards/"+h, bytes.NewReader(data), store.ObjectInfo{
    ContentType:  "application/json",
    CacheControl: process.PublicCacheControl,
    SHA256:       h,
})
if errors.Is(err, store.ErrExists) {
    // Already stored: the same key means the same bytes.
}
```
