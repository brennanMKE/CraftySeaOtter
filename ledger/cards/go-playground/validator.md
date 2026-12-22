# `go-playground/validator`

Card `3be735379c8991d4c25eabb1f365823e4892e5ea68b75504a1cfc7639242136d`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: validator
summary: :100:Go Struct and Field validation, including Cross Field, Cross Struct, Map, Slice and Array diving
status: active
license: MIT
repo: https://github.com/go-playground/validator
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
  - validation
```

## Release

```text
commit: 19397f2388e436535f8705c7f8eae3521d9b4e6e
date: 2026-11-02T15:08:59Z
notes_url: https://github.com/go-playground/validator/releases/tag/v10.30.6
previous:
  -
    commit: 6a9b66661aec1c9f9172781187b6638b7a3f7d31
    date: 2026-09-20T18:22:54Z
    tag: v10.30.5
  -
    commit: dfe35cf8317892133dfe31e36054dcbf36aab604
    date: 2026-09-03T20:50:30Z
    tag: v10.30.4
  -
    commit: ac4c1bab0d4aa957466faa1948af28130767e43a
    date: 2026-05-29T23:26:24Z
    tag: v10.30.3
  -
    commit: b9258bd2b7bbab41c3d99090cac4a659c5f1a60c
    date: 2026-03-31T02:20:07Z
    tag: v10.30.2
  -
    commit: 5010f83a6354aa3eac70826f74b87f73837ea10f
    date: 2025-12-24T16:22:36Z
    tag: v10.30.1
tag: v10.30.6
```

## Install

```text
-
  command: go get github.com/go-playground/validator/v10@v10.30.6
  ecosystem: go
  module: github.com/go-playground/validator/v10
```

## Guidance

```text
pitfalls:
  - Elements of slices and maps are not checked without dive. Write validate:"required,dive"; rules before dive apply to the list, such as max=10 for its length, and rules after it to each element
  - omitempty lets a zero value skip all later rules, so omitempty,min=1 accepts a quantity of 0. Use a pointer with omitnil,min=1
  - required refuses false and 0, not only missing fields. Use a pointer when the zero value is allowed
  - url accepts any scheme, such as javascript: and file:. Use http_url for links. It still accepts loopback addresses, so it does not make a URL safe to fetch from the server
  - Create one validator with validator.New(validator.WithRequiredStructEnabled()). Without the option, required on a struct field is ignored
source: evaluator
written_for_release: v10.30.6
```
