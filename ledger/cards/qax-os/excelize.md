# `qax-os/excelize`

Card `333a6167d035155c1c4b0843c212fdc198502826b92aaa661046e2ec5e8790b9`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: excelize
summary: Go language library for reading and writing Microsoft Excel™ (XLAM / XLSM / XLSX / XLTM / XLTX) spreadsheets
status: active
license: BSD-3-Clause
repo: https://github.com/qax-os/excelize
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
  - spreadsheets
```

## Release

```text
commit: c4331ec2d7aab0546515906032d54b81952bbfa0
date: 2026-11-02T02:41:57Z
notes_url: https://github.com/qax-os/excelize/releases/tag/v2.11.1
previous:
  -
    commit: 90ff348959dd842cbf3a4fbd93a78afbe18db476
    date: 2026-07-06T16:12:44Z
    tag: v2.11.0
  -
    commit: 5ad5ab3af0054c55bdce09f1530085600e9f2e45
    date: 2026-02-24T23:49:47Z
    tag: v2.10.1
  -
    commit: 5252183afdff7f96f0229fc67390bb63aa707861
    date: 2025-10-13T16:13:02Z
    tag: v2.10.0
  -
    commit: 4180c2082e5b79c4d7ac7e8877c9159ae9c9fad3
    date: 2025-05-12T16:16:05Z
    tag: v2.9.1
  -
    commit: f1d1a5dc2b7f1e6a10a9275b2a6e392638457ee7
    date: 2024-10-14T16:04:31Z
    tag: v2.9.0
tag: v2.11.1
```

## Guidance

```text
avoid_when:
  - Plain rows of text: encoding/csv
pitfalls:
  - GetRows leaves out empty cells at the end of a row, so row[2] panics on a short row. Check len(row)
  - GetCellValue and GetRows return the text as displayed: 1234.5678 may read 1,234.57 and a long id 1.23456789012346E+19. Pass Options{RawCellValue: true} for the stored value
  - A cell written with SetCellFormula reads as empty until calculated: use CalcCellValue. SetCellValue with "=1+1" stores text, not a formula
  - StreamWriter needs Flush. Without it the file is written with no error and can't be opened
  - Uploads may unpack to over 16 GB by default. Pass Options{UnzipSizeLimit: n, UnzipXMLSizeLimit: m} with m no larger than n
source: evaluator
use_when:
  - Reading and writing .xlsx files. The module path is github.com/xuri/excelize/v2, not the repo's
written_for_release: v2.11.1
```
