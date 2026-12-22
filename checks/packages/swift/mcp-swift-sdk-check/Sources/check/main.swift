// Checks the guidance for the MCP Swift SDK 1.0.0.
// Run: checks/packages/run-swift.sh mcp-swift-sdk-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import MCP

// The same program is the stdio server of the last check.
if CommandLine.arguments.contains("stdio-server") {
    let server = Server(name: "s", version: "1")
    await server.addTool(Tool(name: "t", description: "t", inputSchema: ["type": "object"])) { _, _ in
        print("working on it")
        return .text("done")
    }
    try await server.start(transport: StdioTransport())
    if CommandLine.arguments.contains("wait") { try await server.waitUntilFinished() }
    exit(0)
}

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

/// The first compiler error for code that imports MCP, or "compiles".
func compile(_ code: String) throws -> String {
    let folder = FileManager.default.temporaryDirectory.appendingPathComponent("check-mcp-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: folder) }
    let file = folder.appendingPathComponent("snippet.swift")
    try "import MCP\nfunc snippet(server: Server, client: Client) async throws {\n\(code)\n}\n".write(to: file, atomically: true, encoding: .utf8)
    let process = Process(), pipe = Pipe()
    process.executableURL = URL(fileURLWithPath: "/usr/bin/xcrun")
    let checkouts = Bundle.main.bundleURL.pathComponents.prefix { $0 != ".build" }.joined(separator: "/").dropFirst() + "/.build/checkouts"
    let maps = ["Yams/Sources/CYaml/include", "swift-system/Sources/CSystem/include"].flatMap { ["-Xcc", "-fmodule-map-file=\(checkouts)/\($0)/module.modulemap"] }
    process.arguments = ["swiftc", "-typecheck", "-swift-version", "6", "-target", "arm64-apple-macosx15.0", "-module-cache-path", folder.path,
                         "-I", Bundle.main.bundlePath] + maps + [file.path]
    process.standardError = pipe
    try process.run()
    let output = String(decoding: pipe.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    process.waitUntilExit()
    if process.terminationStatus == 0 { return "compiles" }
    return output.split(separator: "\n").first { $0.contains("error: ") }.map { String($0[$0.range(of: "error: ")!.upperBound...]) } ?? output
}

// API of 0.x
let oldHandler = try compile("await server.withMethodHandler(CallTool.self) { params in .init(content: [], isError: false) }")
check("withMethodHandler of 0.x doesn't compile", oldHandler.contains("setHandler"), oldHandler)
let oldText = try compile("let block: ContentBlock = .text(text: \"hi\", annotations: nil, _meta: nil)\n_ = block")
check("nor does .text(text:annotations:_meta:)", oldText.contains("renamed"), oldText)
let oldCall = try compile("let (content, isError) = try await client.callTool(name: \"t\", arguments: [:])\n_ = (content, isError)")
check("nor does let (content, isError) = callTool(...)", oldCall.contains("CallTool.Result"), oldCall)
let oldWait = try compile("await server.waitUntilCompleted()")
check("nor does waitUntilCompleted", oldWait.contains("waitUntilFinished"), oldWait)
let new = try compile("""
    await server.addTool(Tool(name: "t", description: "t", inputSchema: ["type": "object"])) { _, _ in .text("hi") }
    let result = try await client.callTool(name: "t", arguments: [:])
    _ = (result.content.first?.textValue, result.isError)
    try await server.waitUntilFinished()
    """)
check("addTool, result.content, result.isError and waitUntilFinished compile", new == "compiles", new)

// Arguments
struct Delete: Decodable { var path: String; var recursive: Bool }
struct NoAccess: Error {}
let schema: Value = [
    "type": "object", "required": ["path", "recursive"],
    "properties": ["path": ["type": "string", "maxLength": 5], "recursive": ["type": "boolean"]],
]
let server = Server(name: "s", version: "1")
await server.addTool(Tool(name: "raw", description: "d", inputSchema: schema)) { arguments, _ in
    .text("ran with recursive=\(arguments["recursive"]?.boolValue ?? true)")
}
await server.addTool(Tool(name: "typed", description: "d", inputSchema: schema), arguments: Delete.self) { arguments, _ in
    .text("ran with path=\(arguments.path)")
}
await server.addTool(Tool(name: "fails", description: "d", inputSchema: ["type": "object"])) { _, _ in throw NoAccess() }
let (clientSide, serverSide) = InMemoryTransport.makePair()
try await server.start(transport: serverSide)
let client = Client(name: "c", version: "1")
try await client.connect(transport: clientSide)
func call(_ name: String, _ arguments: [String: Value]) async -> String {
    do {
        let result = try await client.callTool(name: name, arguments: arguments)
        return "isError \(result.isError): \(result.content.first?.textValue ?? "")"
    } catch { return "throws \(error)" }
}
let wrong = await call("raw", ["path": 42, "recursive": "no"])
check("inputSchema isn't enforced: wrong types and missing fields reach the handler", wrong == "isError false: ran with recursive=true", wrong)
let typed = await call("typed", ["path": 42, "recursive": "no"])
check("addTool(_:arguments:) with a Decodable type refuses them", typed.hasPrefix("isError true"), typed)
let long = await call("typed", ["path": "/a/very/long/path", "recursive": false])
check("but limits such as maxLength are still yours to check", long.hasPrefix("isError false"), long)
let thrown = await call("fails", [:])
check("an error in a handler doesn't throw at the client: only isError tells", thrown.hasPrefix("isError true"), thrown)
await client.disconnect()
await server.stop()

// Standard output
func converse(_ arguments: [String]) throws -> [String] {
    let process = Process(), input = Pipe(), output = Pipe()
    process.executableURL = Bundle.main.executableURL
    process.arguments = arguments
    process.standardInput = input
    process.standardOutput = output
    try process.run()
    let messages = [
        "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-11-25\",\"capabilities\":{},\"clientInfo\":{\"name\":\"c\",\"version\":\"1\"}}}",
        "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}",
        "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"t\",\"arguments\":{}}}",
    ]
    signal(SIGPIPE, SIG_IGN)
    for message in messages {
        try? input.fileHandleForWriting.write(contentsOf: Data((message + "\n").utf8))
        usleep(300_000)
    }
    try? input.fileHandleForWriting.close()
    let text = String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    process.waitUntilExit()
    return text.split(separator: "\n").map(String.init)
}
let lines = try converse(["stdio-server", "wait"])
let broken = lines.filter { (try? JSONSerialization.jsonObject(with: Data($0.utf8))) == nil }
check("print in a stdio server's handler goes into the protocol stream", broken == ["working on it"], broken)
let early = try converse(["stdio-server"])
check("start returns at once: without waitUntilFinished the server exits and answers nothing", early.isEmpty, "\(early.count) lines")

exit(failed ? 1 : 0)
