import CryptoKit
import Foundation

struct Failure: Error, CustomStringConvertible {
    let description: String
    init(_ text: String) { description = text }
}

struct Item: Decodable, Sendable {
    let name: String
    let url: String
    let sha256: String
}

func complain(_ text: String) {
    FileHandle.standardError.write(Data("fetchlist: \(text)\n".utf8))
}

func checksum(of file: URL) throws -> String {
    let handle = try FileHandle(forReadingFrom: file)
    defer { try? handle.close() }
    var hash = SHA256()
    while try autoreleasepool(invoking: {
        guard let block = try handle.read(upToCount: 1 << 20), !block.isEmpty else { return false }
        hash.update(data: block)
        return true
    }) {}
    return hash.finalize().map { String(format: "%02x", $0) }.joined()
}

/// One request that appends what arrives to a file.
final class Transfer: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    enum Outcome { case complete, tryAgain(String), hopeless(String) }

    private let file: FileHandle
    private var problem: Outcome?
    private var done: CheckedContinuation<Outcome, Never>?

    init(file: FileHandle) { self.file = file }

    func run(_ request: URLRequest, timeout: TimeInterval) async -> Outcome {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = timeout // restarts whenever data arrives
        config.urlCache = nil
        let session = URLSession(configuration: config, delegate: self, delegateQueue: nil)
        defer { session.finishTasksAndInvalidate() }
        return await withCheckedContinuation { c in
            done = c
            session.dataTask(with: request).resume()
        }
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse) async -> URLSession.ResponseDisposition {
        do {
            guard let http = response as? HTTPURLResponse else { throw Failure("not an HTTP answer") }
            let have = try file.seekToEnd()
            switch http.statusCode {
            case 200:
                try file.truncate(atOffset: 0) // the whole file, also if we asked for the rest
            case 206:
                guard let range = http.value(forHTTPHeaderField: "Content-Range"), range.hasPrefix("bytes \(have)-") else {
                    try file.truncate(atOffset: 0)
                    problem = .tryAgain("the server sent another part than we asked for")
                    return .cancel
                }
            case 416, 500...599:
                if http.statusCode == 416 { try file.truncate(atOffset: 0) }
                problem = .tryAgain("status \(http.statusCode)")
                return .cancel
            default:
                problem = .hopeless("status \(http.statusCode)")
                return .cancel
            }
            return .allow
        } catch {
            problem = .hopeless("\(error)")
            return .cancel
        }
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        do {
            try file.write(contentsOf: data)
        } catch {
            problem = .hopeless(error.localizedDescription)
            dataTask.cancel()
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
        let outcome = problem ?? error.map { .tryAgain($0.localizedDescription) } ?? .complete
        done?.resume(returning: outcome)
        done = nil
    }
}

struct Fetcher: Sendable {
    let folder: URL
    let scratch: URL
    let timeout: TimeInterval

    func target(_ name: String) throws -> URL {
        let parts = name.split(separator: "/", omittingEmptySubsequences: false)
        guard !name.isEmpty, !name.contains("\0"), parts.allSatisfy({ !["", ".", ".."].contains($0) }) else {
            throw Failure("the name is not allowed")
        }
        // Links inside the folder must not lead out of it either.
        var url = folder
        for part in parts.dropLast() {
            url.append(path: String(part))
            if (try? FileManager.default.destinationOfSymbolicLink(atPath: url.path)) != nil {
                throw Failure("\(url.path) is a symbolic link")
            }
        }
        return url.appending(path: String(parts.last!))
    }

    /// Returns "kept" or "downloaded".
    func fetch(_ item: Item, number: Int) async throws -> String {
        let to = try target(item.name), wanted = item.sha256.lowercased()
        if FileManager.default.fileExists(atPath: to.path), (try? checksum(of: to)) == wanted { return "kept" }
        guard let url = URL(string: item.url), ["http", "https"].contains(url.scheme?.lowercased()) else { throw Failure("bad address \(item.url)") }

        let part = scratch.appending(path: "\(number)")
        guard FileManager.default.createFile(atPath: part.path, contents: nil) else { throw Failure("can't write in \(scratch.path)") }
        defer { try? FileManager.default.removeItem(at: part) }
        let file = try FileHandle(forUpdating: part)
        defer { try? file.close() }

        for attempt in 1... {
            var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalAndRemoteCacheData)
            request.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
            let have = try file.seekToEnd()
            if have > 0 { request.setValue("bytes=\(have)-", forHTTPHeaderField: "Range") }
            let outcome = await Transfer(file: file).run(request, timeout: timeout)
            switch outcome {
            case .complete: break
            case .hopeless(let why): throw Failure(why)
            case .tryAgain(let why):
                if attempt == 5 { throw Failure("gave up after 5 tries: \(why)") }
                try await Task.sleep(for: .seconds(1))
                continue
            }
            break
        }
        try file.synchronize()
        guard try checksum(of: part) == wanted else { throw Failure("the checksum is wrong") }
        try FileManager.default.createDirectory(at: to.deletingLastPathComponent(), withIntermediateDirectories: true)
        guard rename(part.path, to.path) == 0 else { throw Failure(String(cString: strerror(errno))) }
        return "downloaded"
    }
}

func run() async throws -> Bool {
    let usage = Failure("usage: fetchlist [--jobs N] [--timeout SECONDS] list.json DIR")
    var args = Array(CommandLine.arguments.dropFirst()), jobs = 4, timeout = 30.0
    while let option = args.first, option.hasPrefix("--") {
        guard args.count >= 2 else { throw usage }
        switch option {
        case "--jobs":
            guard let n = Int(args[1]), n > 0 else { throw usage }
            jobs = n
        case "--timeout":
            guard let t = Double(args[1]), t > 0 else { throw usage }
            timeout = t
        default: throw usage
        }
        args.removeFirst(2)
    }
    guard args.count == 2 else { throw usage }
    let items: [Item]
    do {
        items = try JSONDecoder().decode([Item].self, from: Data(contentsOf: URL(fileURLWithPath: args[0])))
    } catch {
        throw Failure("can't read the list \(args[0]): \(error)")
    }
    let folder = URL(fileURLWithPath: args[1], isDirectory: true)
    let scratch = folder.appending(path: ".fetchlist-\(UUID().uuidString)", directoryHint: .isDirectory)
    try FileManager.default.createDirectory(at: scratch, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: scratch) }
    let fetcher = Fetcher(folder: folder, scratch: scratch, timeout: timeout)

    var results = Array(repeating: "failed", count: items.count)
    await withTaskGroup(of: (Int, String).self) { group in
        var next = 0
        func startOne() {
            guard next < items.count else { return }
            let i = next
            next += 1
            group.addTask {
                do {
                    return (i, try await fetcher.fetch(items[i], number: i))
                } catch {
                    complain("\(items[i].name): \((error as? Failure)?.description ?? error.localizedDescription)")
                    return (i, "failed")
                }
            }
        }
        for _ in 0..<jobs { startOne() }
        while let (i, result) = await group.next() {
            results[i] = result
            startOne()
        }
    }
    for (item, result) in zip(items, results) { print("\(result) \(item.name)") }
    return !results.contains("failed")
}

do {
    exit(try await run() ? 0 : 1)
} catch {
    complain((error as? Failure)?.description ?? error.localizedDescription)
    exit(1)
}
