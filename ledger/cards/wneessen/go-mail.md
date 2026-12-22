# `wneessen/go-mail`

Card `4155adfe9e391bca8c912ef72c4acf4fca67b4f266cf1d909b3009f534e12329`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: go-mail
summary: 📧 Easy to use, yet comprehensive library for sending mails with Go
status: active
license: MIT
repo: https://github.com/wneessen/go-mail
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
  - email
```

## Release

```text
commit: c9de0036dfb34e1ed2f79ea1c1fccb3c61db501a
date: 2026-11-08T14:08:26Z
notes_url: https://github.com/wneessen/go-mail/releases/tag/v0.8.2
previous:
  -
    commit: 2ac36f08567b2a215ebaffdfebcd8f82f165f256
    date: 2026-07-09T15:57:53Z
    tag: v0.8.1
  -
    commit: 9e0db4c37f7a0282f8e1d9dc86b97f82790cc9c7
    date: 2026-07-04T11:42:15Z
    tag: v0.8.0
  -
    commit: 52312c1ecd6735ecdbda674fe6ac5d7d561939e8
    date: 2026-05-12T15:09:23Z
    tag: v0.7.3
  -
    commit: b56b66cb7beb7d025b0278373ccb78c7d1e6a09b
    date: 2025-09-29T15:20:56Z
    tag: v0.7.2
  -
    commit: 42e92cfe027be04aff72921adb0f72f11d517479
    date: 2025-09-27T08:34:31Z
    tag: v0.7.1
tag: v0.8.2
```

## Install

```text
-
  command: go get github.com/wneessen/go-mail@v0.8.2
  ecosystem: go
```

## Guidance

```text
pitfalls:
  - WithUsername and WithPassword do nothing alone: the message goes out without signing in and without an error if the server allows it. Add WithSMTPAuth(mail.SMTPAuthAutoDiscover)
  - The port is 25 unless set, also with WithSSL and WithTLSPolicy. Use WithTLSPortPolicy(mail.TLSMandatory) for 587 or WithSSLPort(false) for 465
  - The default refuses servers without STARTTLS. Don't answer that with TLSOpportunistic, which then sends in clear text
  - One refused recipient stops the message for all of them. Send one message per person
  - SetBodyString and SetBodyTextTemplate don't escape HTML. Put values from users in mail with SetBodyHTMLTemplate and html/template
source: evaluator
use_when:
  - Sending mail over SMTP with attachments, HTML or authentication
written_for_release: v0.8.2
```
