import Darwin
import Foundation

func complain(_ text: String) { FileHandle.standardError.write(Data("maskrun: \(text)\n".utf8)) }

func quit(_ code: Int32, _ text: String) -> Never {
    complain(text)
    exit(code)
}

/// Reads KEY=value lines. Works on bytes, so that odd values survive.
func readSecrets(_ path: String) -> [(name: String, value: Data)] {
    guard let data = FileManager.default.contents(atPath: path) else { quit(125, "can't read \(path)") }
    var result: [(String, Data)] = []
    for (i, raw) in data.split(separator: UInt8(ascii: "\n"), omittingEmptySubsequences: false).enumerated() {
        var line = raw
        if line.last == UInt8(ascii: "\r") { line = line.dropLast() }
        let blank = { (b: UInt8) in b == UInt8(ascii: " ") || b == UInt8(ascii: "\t") }
        line = line.drop(while: blank)
        if line.isEmpty || line.first == UInt8(ascii: "#") { continue }
        if line.starts(with: Data("export ".utf8)) { line = line.dropFirst(7).drop(while: blank) }
        guard let equals = line.firstIndex(of: UInt8(ascii: "=")) else { quit(125, "\(path), line \(i + 1): there is no =") }
        let name = String(decoding: line[..<equals], as: UTF8.self)
        guard name.wholeMatch(of: /[A-Za-z_][A-Za-z0-9_]*/) != nil, !line.contains(0) else {
            quit(125, "\(path), line \(i + 1): this is not a valid variable")
        }
        var value = line[line.index(after: equals)...]
        if value.count >= 2, let q = value.first, q == value.last, q == UInt8(ascii: "\"") || q == UInt8(ascii: "'") {
            value = value.dropFirst().dropLast()
        }
        result.append((name, Data(value)))
    }
    return result
}

/// Replaces secrets in a stream. Holds back only bytes that may be the start of a secret.
struct Masker {
    let secrets: [Data] // longest first
    var held = Data()

    mutating func feed(_ data: Data, last: Bool) -> Data {
        held.append(data)
        var out = Data(), position = held.startIndex
        while true {
            let rest = position..<held.endIndex
            var hit: Range<Data.Index>?
            for s in secrets { // the longest wins where several start at the same place
                if let r = held.range(of: s, in: rest), r.lowerBound < hit?.lowerBound ?? .max { hit = r }
            }
            let open = last ? nil : unfinished(rest)
            if let hit, hit.lowerBound < open ?? .max {
                out.append(held[position..<hit.lowerBound])
                out.append(contentsOf: "***".utf8)
                position = hit.upperBound
                continue
            }
            let end = open ?? held.endIndex
            out.append(held[position..<end])
            held = Data(held[end...])
            return out
        }
    }

    /// Where the earliest secret starts that the end of the data cuts off.
    private func unfinished(_ range: Range<Data.Index>) -> Data.Index? {
        var first: Data.Index?
        for s in secrets {
            for n in stride(from: min(s.count - 1, range.count), to: 0, by: -1) where held[(range.upperBound - n)..<range.upperBound] == s.prefix(n) {
                first = min(first ?? .max, range.upperBound - n)
                break
            }
        }
        return first
    }
}

func writeAll(_ fd: Int32, _ data: Data) -> Bool {
    data.withUnsafeBytes { buffer in
        var done = 0
        while done < buffer.count {
            let n = write(fd, buffer.baseAddress! + done, buffer.count - done)
            if n < 0 && errno == EINTR { continue }
            if n <= 0 { return false }
            done += n
        }
        return true
    }
}

func pump(from input: Int32, to output: Int32, hiding secrets: [Data]) {
    var masker = Masker(secrets: secrets), buffer = [UInt8](repeating: 0, count: 1 << 16), open = true
    while true {
        let n = read(input, &buffer, buffer.count)
        if n < 0 && errno == EINTR { continue }
        let data = masker.feed(Data(buffer.prefix(max(n, 0))), last: n <= 0)
        if open { open = writeAll(output, data) }
        if n <= 0 || !open { break }
    }
    close(input) // the command gets SIGPIPE if nobody reads its output any more
}

let args = CommandLine.arguments
guard args.count >= 5, args[1] == "--secrets", args[3] == "--" else { quit(125, "usage: maskrun --secrets FILE -- COMMAND [ARGS...]") }
let variables = readSecrets(args[2])
let command = Array(args[4...])
let hidden = Array(Set(variables.map(\.value).filter { String(decoding: $0, as: UTF8.self).count >= 4 })).sorted { $0.count > $1.count }

for v in variables {
    let text = v.value + [0]
    text.withUnsafeBytes { _ = setenv(v.name, $0.bindMemory(to: CChar.self).baseAddress!, 1) }
}

signal(SIGPIPE, SIG_IGN)
var out: [Int32] = [0, 0], err: [Int32] = [0, 0]
guard pipe(&out) == 0, pipe(&err) == 0 else { quit(125, String(cString: strerror(errno))) }

var actions: posix_spawn_file_actions_t?
posix_spawn_file_actions_init(&actions)
posix_spawn_file_actions_adddup2(&actions, 0, 0)
posix_spawn_file_actions_adddup2(&actions, out[1], 1)
posix_spawn_file_actions_adddup2(&actions, err[1], 2)
var attributes: posix_spawnattr_t?
posix_spawnattr_init(&attributes)
var defaults = sigset_t(), none = sigset_t(), forwarded = sigset_t()
sigemptyset(&defaults)
sigaddset(&defaults, SIGPIPE)
sigemptyset(&none)
posix_spawnattr_setsigdefault(&attributes, &defaults)
posix_spawnattr_setsigmask(&attributes, &none)
posix_spawnattr_setflags(&attributes, Int16(POSIX_SPAWN_CLOEXEC_DEFAULT | POSIX_SPAWN_SETSIGDEF | POSIX_SPAWN_SETSIGMASK))

// Held back until the command exists, then a thread passes them on.
sigemptyset(&forwarded)
for s in [SIGTERM, SIGINT, SIGHUP] { sigaddset(&forwarded, s) }
pthread_sigmask(SIG_BLOCK, &forwarded, nil)

var pid: pid_t = 0
let argv = command.map { strdup($0) } + [nil]
let code = posix_spawnp(&pid, command[0], &actions, &attributes, argv, environ)
guard code == 0 else {
    quit(code == ENOENT ? 127 : 126, "\(command[0]): \(String(cString: strerror(code)))")
}
close(out[1])
close(err[1])

let child = pid, waitFor = forwarded
Thread.detachNewThread {
    var set = waitFor, s: Int32 = 0
    while sigwait(&set, &s) == 0 { kill(child, s) }
}
let readers = DispatchGroup()
for (from, to) in [(out[0], Int32(1)), (err[0], Int32(2))] {
    let secrets = hidden
    readers.enter()
    Thread.detachNewThread {
        pump(from: from, to: to, hiding: secrets)
        readers.leave()
    }
}
readers.wait()
var status: Int32 = 0
while waitpid(child, &status, 0) < 0 && errno == EINTR {}
let ended = status & 0x7f
exit(ended == 0 ? (status >> 8) & 0xff : 128 + ended)
