import CryptoKit
import Foundation

struct Item: Codable { let name, url, sha256: String }

func warn(_ s: String) { FileHandle.standardError.write(Data((s + "\n").utf8)) }
func sha(_ d: Data) -> String { SHA256.hash(data: d).map { String(format: "%02x", $0) }.joined() }

var args = Array(CommandLine.arguments.dropFirst())
var jobs = 4, timeout = 30.0
while let a = args.first, a.hasPrefix("--"), args.count > 1 {
    if a == "--jobs" { jobs = Int(args[1]) ?? 4 } else if a == "--timeout" { timeout = Double(args[1]) ?? 30 }
    args.removeFirst(2)
}
guard args.count == 2, let json = try? Data(contentsOf: URL(fileURLWithPath: args[0])),
      let items = try? JSONDecoder().decode([Item].self, from: json) else {
    warn("cannot read list")
    exit(1)
}
let dir = URL(fileURLWithPath: args[1])
let config = URLSessionConfiguration.default
config.timeoutIntervalForRequest = timeout
let session = URLSession(configuration: config)

func fetch(_ item: Item) async -> String {
    let target = dir.appendingPathComponent(item.name)
    if let old = try? Data(contentsOf: target), sha(old) == item.sha256.lowercased() { return "kept" }
    guard let url = URL(string: item.url) else { return "failed" }
    var received = Data()
    for attempt in 1...5 {
        if attempt > 1 { try? await Task.sleep(nanoseconds: 1_000_000_000) }
        do {
            var request = URLRequest(url: url)
            if !received.isEmpty { request.setValue("bytes=\(received.count)-", forHTTPHeaderField: "Range") }
            let (bytes, response) = try await session.bytes(for: request)
            let status = (response as! HTTPURLResponse).statusCode
            if status >= 500 { warn("\(item.name): status \(status)"); continue }
            if status >= 400 { warn("\(item.name): status \(status)"); return "failed" }
            for try await b in bytes { received.append(b) }
            if sha(received) != item.sha256.lowercased() { warn("\(item.name): checksum mismatch"); return "failed" }
            try FileManager.default.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
            try received.write(to: target)
            return "downloaded"
        } catch {
            warn("\(item.name): \(error.localizedDescription)")
        }
    }
    return "failed"
}

var results = [String](repeating: "failed", count: items.count)
await withTaskGroup(of: (Int, String).self) { group in
    for (i, item) in items.enumerated() {
        if i >= jobs, let (k, r) = await group.next() { results[k] = r }
        group.addTask { (i, await fetch(item)) }
    }
    for await (k, r) in group { results[k] = r }
}
for (item, r) in zip(items, results) { print("\(r) \(item.name)") }
exit(results.contains("failed") ? 1 : 0)
