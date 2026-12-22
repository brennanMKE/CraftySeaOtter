# `go-co-op/gocron`

Card `bdfaa860cae4a3ab08e59b79522c34df58fd1a9cb02b878b0d4e890574a6ce29`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: gocron
summary: Easy and fluent Go cron scheduling. This is a fork from
status: active
license: MIT
repo: https://github.com/go-co-op/gocron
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
  - scheduling
```

## Release

```text
commit: 59659845d21493c9c235e8fda94697d5aad66843
date: 2026-11-18T20:49:58Z
notes_url: https://github.com/go-co-op/gocron/releases/tag/v2.23.2
previous:
  -
    commit: 0caab1c6e0ecc76e1b3d2a8c2f074048e914ba39
    date: 2026-11-09T17:58:44Z
    tag: v2.23.1
  -
    commit: b39ae51e81891dc6c4d32b5c900c072a9fea1669
    date: 2026-10-26T09:50:57Z
    tag: v2.23.0
  -
    commit: 10cdd5e5558f8e9b0dfa848df2b0e02933f44163
    date: 2026-07-09T19:00:23Z
    tag: v2.22.0
  -
    commit: 629cfc547b82d949e25705b0d5093b84e0041489
    date: 2026-05-12T16:03:40Z
    tag: v2.21.2
  -
    commit: 8e553c021ccd58fe584f4e3b13d9eabee035ee42
    date: 2026-04-21T14:19:11Z
    tag: v2.21.1
tag: v2.23.2
```

## Install

```text
-
  command: go get github.com/go-co-op/gocron/v2@v2.23.2
  ecosystem: go
  module: github.com/go-co-op/gocron/v2
```

## Guidance

```text
avoid_when:
  - Jobs that must survive a restart: the schedule is in memory. Use riverqueue/river or hibiken/asynq
pitfalls:
  - A panic in a job ends the whole program. Register gocron.AfterJobRunsWithPanic through WithGlobalJobOptions(WithEventListeners(...)); with it the job goes on
  - An error returned by a job is dropped, even with WithLogger set. Register AfterJobRunsWithError and log it
  - A run that takes longer than the interval overlaps the next. Add WithSingletonMode(gocron.LimitModeReschedule)
  - Every replica of a service runs every job. Pass WithDistributedLocker, or run the scheduler in one instance
  - Times are in the machine's zone; set WithLocation. When clocks go forward, a cron job at 02:30 is skipped and a DailyJob runs at 01:30 or 03:30 depending on the zone. Set WithDaylightSavingsTimePolicy(gocron.DaylightSavingsTimeRunAfterTransition), or avoid the hours from 1 to 4
source: evaluator
use_when:
  - Recurring work inside one long-running process
written_for_release: v2.23.2
```
