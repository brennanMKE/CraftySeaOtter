// Checks the guidance for Process.
// Run: swift builtin/checks/process/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

// The broken-pipe test runs in a second copy of this program.
if let mode = ProcessInfo.processInfo.environment["OTTO_CHECK_PIPE"] {
    if mode == "ignore" { signal(SIGPIPE, SIG_IGN) }
    let child = Process(), input = Pipe()
    child.executableURL = URL(filePath: "/usr/bin/true"); child.standardInput = input
    try child.run(); child.waitUntilExit()
    do { try input.fileHandleForWriting.write(contentsOf: Data(count: 100)) } catch { print("caught") }
    exit(0)
}

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

func shell(_ script: String) -> (process: Process, out: Pipe, err: Pipe) {
    let p = Process(), o = Pipe(), e = Pipe()
    p.executableURL = URL(filePath: "/bin/sh"); p.arguments = ["-c", script]
    p.standardOutput = o; p.standardError = e
    return (p, o, e)
}
func exits(_ p: Process, within seconds: Double) -> Bool {
    let end = Date().addingTimeInterval(seconds)
    while p.isRunning && Date() < end { usleep(10_000) }
    return !p.isRunning
}

// 1. A pipe holds 64 KB.
for (bytes, finishes) in [(65_536, true), (65_537, false)] {
    let s = shell("head -c \(bytes) /dev/zero")
    try s.process.run()
    let done = exits(s.process, within: 1.5)
    check("with \(bytes) unread bytes in a pipe the child \(finishes ? "exits" : "never exits, so waitUntilExit() hangs")", done == finishes, done ? "exited" : "still running")
    s.process.terminate(); s.process.waitUntilExit()
}
let noisy = "head -c 200000 /dev/zero >&2; echo done"
do {
    let s = shell(noisy)
    try s.process.run()
    let read = DispatchWorkItem { _ = s.out.fileHandleForReading.readDataToEndOfFile() }
    DispatchQueue.global().async(execute: read)
    let stuck = read.wait(timeout: .now() + 1.5) == .timedOut
    check("reading all of stdout first hangs if the child fills stderr", stuck, stuck ? "still reading" : "finished")
    s.process.terminate()
}
do {
    let s = shell(noisy)
    try s.process.run()
    nonisolated(unsafe) var err = Data()
    let group = DispatchGroup()
    DispatchQueue.global().async(group: group) { err = s.err.fileHandleForReading.readDataToEndOfFile() }
    let out = s.out.fileHandleForReading.readDataToEndOfFile()
    group.wait(); s.process.waitUntilExit()
    check("reading both at once, then waiting, works", out.count == 5 && err.count == 200_000, "\(out.count) and \(err.count) bytes")
}

// 2. A grandchild keeps the pipe open.
func readTime(_ script: String, stop: (Process) -> Void) throws -> Duration {
    let s = shell(script)
    try s.process.run()
    usleep(300_000)
    stop(s.process)
    s.process.waitUntilExit()
    return ContinuousClock().measure { _ = s.out.fileHandleForReading.readDataToEndOfFile() }
}
let left = try readTime("sleep 2 & echo hi") { _ in }
check("when the child has exited, reading still waits for a background process it started", left > .seconds(1), "more than 1 second")
let interrupted = try readTime("sleep 2 & wait") { $0.interrupt() }
check("interrupt() stops only the child, so reading waits", interrupted > .seconds(1), "more than 1 second")
let terminated = try readTime("sleep 2 & wait") { $0.terminate() }
check("on macOS 27 terminate() stops the background process as well", terminated < .seconds(1), "less than 1 second")

// 3. Writing to a child that has exited.
func copy(_ mode: String) throws -> (Process, String) {
    let p = Process(), o = Pipe()
    p.executableURL = URL(filePath: "/usr/bin/env"); p.arguments = ["swift", #filePath]
    p.environment = ProcessInfo.processInfo.environment.merging(["OTTO_CHECK_PIPE": mode]) { $1 }
    p.standardOutput = o; p.standardError = FileHandle.nullDevice
    try p.run()
    let text = String(decoding: o.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    p.waitUntilExit()
    return (p, text)
}
let (killed, _) = try copy("default")
check("writing to the stdin of a child that has exited kills your process with SIGPIPE", killed.terminationReason == .uncaughtSignal && killed.terminationStatus == SIGPIPE, "signal \(killed.terminationStatus)")
let (alive, said) = try copy("ignore")
check("after signal(SIGPIPE, SIG_IGN) the write throws instead", alive.terminationStatus == 0 && said == "caught\n", said.trimmingCharacters(in: .newlines))

// 4. No PATH lookup.
let bare = Process()
bare.executableURL = URL(filePath: "ls")
var thrown = false
do { try bare.run(); bare.waitUntilExit() } catch { thrown = true }
check("a bare command name is a path in the current directory, so run() throws", thrown, "error")
let env = Process(), envOut = Pipe()
env.executableURL = URL(filePath: "/usr/bin/env"); env.arguments = ["echo", "found"]; env.standardOutput = envOut
try env.run()
let found = String(decoding: envOut.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
check("/usr/bin/env looks it up in PATH", found == "found\n", found.trimmingCharacters(in: .newlines))

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
