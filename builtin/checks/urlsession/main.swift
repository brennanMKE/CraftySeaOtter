// Checks the guidance for URLSession.
// Run: swift builtin/checks/urlsession/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
// It talks to two servers of its own on the loopback address. Its sessions are
// ephemeral, so no cookie or cache file is written.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

final class Server: @unchecked Sendable {
    private(set) var port: UInt16 = 0
    private var seen: [String] = []
    private let lock = NSLock()
    init(_ reply: @escaping @Sendable (_ request: String, _ number: Int) -> String) {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        var address = sockaddr_in()
        address.sin_family = sa_family_t(AF_INET); address.sin_addr.s_addr = inet_addr("127.0.0.1")
        var size = socklen_t(MemoryLayout<sockaddr_in>.size)
        withUnsafeMutablePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { _ = bind(fd, $0, size); listen(fd, 16); getsockname(fd, $0, &size) }
        }
        port = UInt16(bigEndian: address.sin_port)
        Thread.detachNewThread { [self] in
            while true {
                let c = accept(fd, nil, nil)
                Thread.detachNewThread { [self] in
                    var request = "", buffer = [UInt8](repeating: 0, count: 65536)
                    while !request.contains("\r\n\r\n") {
                        let n = read(c, &buffer, buffer.count)
                        if n <= 0 { break }
                        request += String(decoding: buffer[..<n], as: UTF8.self)
                    }
                    if !request.isEmpty {
                        let number = lock.withLock { seen.append(request); return seen.count }
                        let answer = reply(request, number)
                        _ = answer.withCString { write(c, $0, strlen($0)) }
                    }
                    close(c)
                }
            }
        }
    }
    func take() -> [String] { lock.withLock { defer { seen = [] }; return seen } }
    func url(_ path: String) -> URL { URL(string: "http://127.0.0.1:\(port)\(path)")! }
}
func response(_ status: String, _ headers: String = "", _ body: String = "") -> String {
    "HTTP/1.1 \(status)\r\nContent-Length: \(body.utf8.count)\r\nConnection: close\r\n\(headers)\r\n\(body)"
}
func has(_ request: String?, _ header: String) -> Bool { request?.lowercased().contains("\r\n\(header.lowercased()):") ?? false }

let other = Server { _, _ in response("200 OK", "", "other") }
let otherPort = other.port
let main = Server { request, number in
    let path = request.split(separator: " ")[1]
    switch path {
    case "/away": return response("302 Found", "Location: http://localhost:\(otherPort)/x\r\n")
    case "/here": return response("302 Found", "Location: /x\r\n")
    case "/slow": sleep(2); return response("200 OK")
    case "/dated": return response("200 OK", "Last-Modified: Mon, 01 Jan 2024 00:00:00 GMT\r\n", "version \(number)")
    default: return response("200 OK", "", "ok")
    }
}

// 1. Headers of a request, after a redirect.
let session = URLSession(configuration: .ephemeral)
func request(_ path: String) -> URLRequest {
    var r = URLRequest(url: main.url(path))
    r.setValue("Bearer T", forHTTPHeaderField: "Authorization"); r.setValue("K", forHTTPHeaderField: "X-Api-Key")
    return r
}
_ = try await session.data(for: request("/here"))
let here = main.take().last
check("a redirect drops the request's Authorization, even on the same host", !has(here, "Authorization"), "absent")
_ = try await session.data(for: request("/away"))
_ = main.take()
let away = other.take().last
check("a redirect to another host carries other headers, such as X-Api-Key", has(away, "X-Api-Key") && !has(away, "Authorization"), "X-Api-Key sent")

// 2. Headers of the configuration.
let configuration = URLSessionConfiguration.ephemeral
configuration.httpAdditionalHeaders = ["Authorization": "Bearer T"]
_ = try await URLSession(configuration: configuration).data(from: main.url("/away"))
_ = main.take()
check("Authorization in httpAdditionalHeaders is sent to the other host", has(other.take().last, "Authorization"), "Authorization sent")

final class SameHost: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest) async -> URLRequest? {
        guard let from = task.originalRequest, let a = from.url, let b = request.url,
              a.scheme == b.scheme, a.host() == b.host(), a.port == b.port else { return nil }
        var next = request
        next.setValue(from.value(forHTTPHeaderField: "Authorization"), forHTTPHeaderField: "Authorization")
        return next
    }
}
_ = try await session.data(for: request("/here"), delegate: SameHost())
check("a delegate can set Authorization again on the same host", has(main.take().last, "Authorization"), "Authorization sent")
let (_, stopped) = try await session.data(for: request("/away"), delegate: SameHost())
_ = main.take()
check("and refuse a redirect to another host", other.take().isEmpty && (stopped as! HTTPURLResponse).statusCode == 302, "302, nothing sent")

// 3. Cancellation.
let task = Task { try await session.data(from: main.url("/slow")) }
try await Task.sleep(for: .milliseconds(200))
task.cancel()
do { _ = try await task.value } catch {
    check("a cancelled task throws URLError.cancelled, not CancellationError", (error as? URLError)?.code == .cancelled && !(error is CancellationError), type(of: error))
}
_ = main.take()

// 4. Caching without cache headers.
func body(_ r: URLRequest) async throws -> String { String(decoding: try await session.data(for: r).0, as: UTF8.self) }
var dated = URLRequest(url: main.url("/dated"))
let one = try await body(dated), two = try await body(dated)
check("a response with only Last-Modified is served from the cache", one == "version 1" && two == "version 1", "\(one), \(two)")
dated.cachePolicy = .reloadIgnoringLocalCacheData
let three = try await body(dated)
check("with .reloadIgnoringLocalCacheData the server is asked", three == "version 2", three)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
