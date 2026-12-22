# `modelcontextprotocol/swift-sdk`

Card `7fe9f29a087db3e6583a2f26a358fe60d37dfe7cc6666dea15880c921772d7d1`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: swift-sdk
summary: The official Swift SDK for Model Context Protocol servers and clients. Maintained in collaboration with Apple
status: active
repo: https://github.com/modelcontextprotocol/swift-sdk
docs:
  agents: AGENTS.md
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
    - visionos
    - watchos
keywords:
  - mcp
```

## Release

```text
commit: b91d1f08f156dafb5028e59f652b02a2ead029fa
date: 2026-12-16T18:04:22Z
notes_url: https://github.com/modelcontextprotocol/swift-sdk/releases/tag/1.0.0
previous:
  -
    commit: a0ae212ebf6eab5f754c3129608bc5557637e605
    date: 2026-05-07T08:37:25Z
    tag: 0.12.1
  -
    commit: 6132fd4b5b4217ce4717c4775e4607f5c3120129
    date: 2026-03-24T09:23:58Z
    tag: 0.12.0
  -
    commit: 6112a3995a992d159ad0e82c2d62a008ce932666
    date: 2026-02-19T12:04:17Z
    tag: 0.11.0
  -
    commit: c0407a0b52677cb395d824cac2879b963075ba8c
    date: 2025-09-23T20:55:14Z
    tag: 0.10.2
  -
    commit: f1b50e6de22b5206068bb09851d585f560d893c4
    date: 2025-08-14T11:38:07Z
    tag: 0.10.1
tag: 1.0.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/modelcontextprotocol/swift-sdk --from 1.0.0
  ecosystem: swift
```

## Guidance

```text
avoid_when:
  - The app must run on systems before macOS 15 or iOS 18, which 1.0.0 requires
pitfalls:
  - 1.0.0 (December 2026) renamed much of 0.x: withMethodHandler(CallTool.self) is setHandler(for:_:) or, simpler, addTool; .text(text:annotations:_meta:) is .text(_:); waitUntilCompleted is waitUntilFinished; callTool returns a result, not a tuple
  - inputSchema is only sent to the client, never enforced: wrong types and missing fields reach the handler. Use addTool with arguments: and a Decodable type, which refuses them, and check paths, lengths and ranges yourself
  - print in a stdio server writes into the protocol stream. Log to standard error
  - start returns at once. Without waitUntilFinished the program ends and answers nothing
  - callTool doesn't throw when a tool fails. Check result.isError before using result.content
source: evaluator
use_when:
  - Writing an MCP server or client in Swift, over standard input and output, HTTP or in one process
written_for_release: 1.0.0
```

## Minimal example

```text
struct Delete: Decodable { var path: String }
let server = Server(name: "files", version: "1.0.0")
await server.addTool(Tool(name: "delete", description: "Deletes a file", inputSchema: schema), arguments: Delete.self) { arguments, _ in
    .text("Deleted \(arguments.path)")
}
try await server.start(transport: StdioTransport())
try await server.waitUntilFinished()
```
