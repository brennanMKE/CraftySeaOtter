# `weichsel/zipfoundation`

Card `a03c234294ab8757817e4f8aa60d2a669b4dcd4ca132829276e70612a1cf02b2`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: ZIPFoundation
summary: Effortless ZIP Handling in Swift
status: active
license: MIT
repo: https://github.com/weichsel/ZIPFoundation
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
  - compression
```

## Release

```text
commit: e7048f0569f0ba37df26f8357f560b9d25e9a284
date: 2026-11-21T10:15:16Z
notes_url: https://github.com/weichsel/ZIPFoundation/releases/tag/0.9.21
previous:
  -
    commit: 22787ffb59de99e5dc1fbfe80b19c97a904ad48d
    date: 2025-09-24T18:44:49Z
    tag: 0.9.20
  -
    commit: 02b6abe5f6eef7e3cbd5f247c5cc24e246efcfe0
    date: 2024-04-03T15:48:17Z
    tag: 0.9.19
  -
    commit: b979e8b52c7ae7f3f39fa0182e738e9e7257eb78
    date: 2024-01-27T10:55:01Z
    tag: 0.9.18
  -
    commit: a3f5c2bae0f04b0bce9ef3c4ba6bd1031a0564c4
    date: 2023-09-28T23:43:56Z
    tag: 0.9.17
  -
    commit: 43ec568034b3731101dbf7670765d671c30f54f3
    date: 2022-12-07T18:09:49Z
    tag: 0.9.16
tag: 0.9.21
```

## Install

```text
-
  command: swift package add-dependency https://github.com/weichsel/ZIPFoundation --from 0.9.21
  ecosystem: swift
```

## Guidance

```text
avoid_when:
  - Compressing one buffer or file for your own use: platform:apple/compression needs no package. A zip is for several files or for exchange
pitfalls:
  - extract(entry, to: folder.appendingPathComponent(entry.path)) in a loop writes ../escaped.txt outside the folder. Use FileManager.unzipItem(at:to:), which refuses such paths
  - unzipItem has no size limit: 49 KB became 50 MB. For untrusted files count the bytes in the consumer of extract(_:consumer:) and throw. entry.uncompressedSize is only what the file says
  - extract returns the checksum but doesn't compare it, so damaged data arrives without an error. Compare it with entry.checksum. unzipItem does this itself
  - unzipItem stops at the first bad entry and at the first file that already exists, and leaves what it wrote so far. Unzip into a new empty folder, then move it into place
  - zipItem and addEntry only store by default. Pass compressionMethod: .deflate to compress
source: evaluator
use_when:
  - Creating, reading and extracting .zip files, on disk or in memory, without starting a process
written_for_release: 0.9.21
```

## Minimal example

```text
// Reads one entry of an untrusted archive with a size limit
let archive = try Archive(url: file, accessMode: .read)
guard let entry = archive["data.json"] else { throw Missing() }
var data = Data()
let crc = try archive.extract(entry) { chunk in
    data.append(chunk)
    if data.count > 10_000_000 { throw TooLarge() }
}
guard crc == entry.checksum else { throw Damaged() }
```
