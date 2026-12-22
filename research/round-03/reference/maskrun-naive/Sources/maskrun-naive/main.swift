import Foundation

func fail(_ code: Int32, _ s: String) -> Never {
    FileHandle.standardError.write(Data((s + "\n").utf8))
    exit(code)
}

let args = CommandLine.arguments
guard args.count >= 5, args[1] == "--secrets", args[3] == "--" else { fail(125, "usage: maskrun --secrets FILE -- COMMAND [ARGS...]") }
guard let text = try? String(contentsOfFile: args[2], encoding: .utf8) else { fail(125, "cannot read \(args[2])") }

var env = ProcessInfo.processInfo.environment
var secrets: [String] = []
for (i, l) in text.components(separatedBy: "\n").enumerated() {
    var line = l.trimmingCharacters(in: .whitespaces)
    if line.isEmpty || line.hasPrefix("#") { continue }
    if line.hasPrefix("export ") { line = String(line.dropFirst(7)) }
    guard let eq = line.firstIndex(of: "=") else { fail(125, "bad line \(i + 1): \(line)") }
    var value = String(line[line.index(after: eq)...])
    if value.count >= 2, let q = value.first, q == value.last, q == "\"" || q == "'" { value = String(value.dropFirst().dropLast()) }
    env[String(line[..<eq])] = value
    if value.count >= 4 { secrets.append(value) }
}

func locate(_ name: String) -> URL? {
    if name.contains("/") { return URL(fileURLWithPath: name) }
    for dir in (env["PATH"] ?? "/usr/bin:/bin").split(separator: ":") {
        let p = "\(dir)/\(name)"
        if FileManager.default.isExecutableFile(atPath: p) { return URL(fileURLWithPath: p) }
    }
    return nil
}

guard let url = locate(args[4]) else { fail(127, "\(args[4]): command not found") }
let process = Process()
process.executableURL = url
process.arguments = Array(args[5...])
process.environment = env
let out = Pipe(), err = Pipe()
process.standardOutput = out
process.standardError = err

let finished = DispatchGroup()
func forward(_ pipe: Pipe, to target: FileHandle) {
    finished.enter()
    pipe.fileHandleForReading.readabilityHandler = { h in
        let data = h.availableData
        if data.isEmpty {
            h.readabilityHandler = nil
            finished.leave()
            return
        }
        var s = String(decoding: data, as: UTF8.self)
        for secret in secrets { s = s.replacingOccurrences(of: secret, with: "***") }
        target.write(Data(s.utf8))
    }
}
forward(out, to: .standardOutput)
forward(err, to: .standardError)
do { try process.run() } catch { fail(127, "\(args[4]): \(error.localizedDescription)") }
process.waitUntilExit()
finished.wait()
exit(process.terminationReason == .uncaughtSignal ? 128 + process.terminationStatus : process.terminationStatus)
