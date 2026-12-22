// Checks the guidance for Vapor 4.122.4. Uses a port on 127.0.0.1.
// Run: checks/packages/run-swift.sh vapor-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import Vapor

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
/// Runs one request against an app that `configure` sets up.
func respond(_ method: HTTPMethod = .GET, _ headers: HTTPHeaders = [:], body: String? = nil, _ configure: (Application) throws -> Void) async throws -> Response {
    let app = try await Application.make(.testing)
    app.logger.logLevel = .critical
    do {
        try configure(app)
        let request = Request(application: app, method: method, url: "/", headers: headers, collectedBody: body.map { ByteBuffer(string: $0) }, remoteAddress: try .init(ipAddress: "127.0.0.1", port: 1), on: app.eventLoopGroup.any())
        let response = try await app.responder.respond(to: request).get()
        try await app.asyncShutdown()
        return response
    } catch { try? await app.asyncShutdown(); throw error }
}
func text(_ response: Response) -> String { response.body.string ?? "" }

// Sessions
let session = try await respond { app in
    app.middleware.use(app.sessions.middleware)
    app.get { request in request.session.data["user"] = "1"; return "ok" }
}
let cookie = session.headers.setCookie?["vapor-session"]
check("the session cookie has neither Secure nor HttpOnly by default", cookie?.isSecure == false && cookie?.isHTTPOnly == false, "Secure \(cookie?.isSecure as Any), HttpOnly \(cookie?.isHTTPOnly as Any)")
let strict = try await respond { app in
    app.sessions.configuration = .init(cookieName: "sid") { .init(string: $0.string, maxAge: 604_800, isSecure: true, isHTTPOnly: true, sameSite: .lax) }
    app.middleware.use(app.sessions.middleware)
    app.get { request in request.session.data["user"] = "1"; return "ok" }
}
check("app.sessions.configuration sets both", strict.headers.setCookie?["sid"]?.isSecure == true && strict.headers.setCookie?["sid"]?.isHTTPOnly == true, strict.headers.setCookie?["sid"].map { "Secure \($0.isSecure), HttpOnly \($0.isHTTPOnly)" } ?? "none")

// CORS
let anyOrigin = try await respond(.GET, ["Origin": "https://evil.example"]) { app in
    app.middleware.use(CORSMiddleware(configuration: .init(allowedOrigin: .originBased, allowedMethods: [.GET], allowedHeaders: [.accept], allowCredentials: true)))
    app.get { _ in "secret" }
}
let allowed = [anyOrigin.headers.first(name: .accessControlAllowOrigin) ?? "none", anyOrigin.headers.first(name: .accessControlAllowCredentials) ?? "none"]
check("allowedOrigin: .originBased allows every origin, also with allowCredentials: true", allowed == ["https://evil.example", "true"], allowed)
let standard = CORSMiddleware.Configuration.default().allowedOrigin
if case .originBased = standard { check("and it is what CORSMiddleware() uses", true, standard) } else { check("and it is what CORSMiddleware() uses", false, standard) }
func cors() -> CORSMiddleware { CORSMiddleware(configuration: .init(allowedOrigin: .any(["https://app.example"]), allowedMethods: [.GET], allowedHeaders: [.accept])) }
let listed = try await respond(.GET, ["Origin": "https://evil.example"]) { app in app.middleware.use(cors()); app.get { _ in "secret" } }
check("with allowedOrigin: .any([...]) another origin isn't allowed", listed.headers.first(name: .accessControlAllowOrigin) != "https://evil.example", listed.headers.first(name: .accessControlAllowOrigin) ?? "none")
func failing(at position: Middlewares.Position) async throws -> String {
    try await respond(.GET, ["Origin": "https://app.example"]) { app in
        app.middleware.use(cors(), at: position)
        app.get { _ -> String in throw Abort(.unauthorized) }
    }.headers.first(name: .accessControlAllowOrigin) ?? "none"
}
let end = try await failing(at: .end), beginning = try await failing(at: .beginning)
check("added the usual way it is missing on error responses, so a browser app can't read the 401; at: .beginning fixes that", end == "none" && beginning == "https://app.example", "end: \(end), beginning: \(beginning)")

// Client address
let address = try await respond(.GET, ["X-Forwarded-For": "127.0.0.9"]) { app in
    app.get { request in "\(request.peerAddress?.ipAddress ?? "nil") \(request.remoteAddress?.ipAddress ?? "nil")" }
}
check("peerAddress believes X-Forwarded-For from any client; remoteAddress is the connection's", text(address) == "127.0.0.9 127.0.0.1", text(address))

// Input
struct SignUp: Content, Validatable {
    var name: String
    static func validations(_ validations: inout Validations) { validations.add("name", as: String.self, is: .count(3...)) }
}
let json: HTTPHeaders = ["Content-Type": "application/json"]
let decoded = try await respond(.POST, json, body: "{\"name\":\"\"}") { app in app.post { try $0.content.decode(SignUp.self).name.isEmpty ? "accepted" : "?" } }
check("content.decode doesn't run a type's validations", text(decoded) == "accepted", text(decoded))
let validated = try await respond(.POST, json, body: "{\"name\":\"\"}") { app in app.post { request in try SignUp.validate(content: request); return try request.content.decode(SignUp.self).name } }
check("SignUp.validate(content:) before it gives 400", validated.status == .badRequest, validated.status.code)

// Body size and passwords
let app = try await Application.make(.testing)
let limit = app.routes.defaultMaxBodySize.value
check("a request body is limited to 16 KB unless the route or defaultMaxBodySize says more", limit == 16_384, limit)
app.logger.logLevel = .critical
app.post("small") { _ in "ok" }
app.on(.POST, "large", body: .collect(maxSize: "1mb")) { _ in "ok" }
try await app.server.start(address: .hostname("127.0.0.1", port: 0))
let port = app.http.server.shared.localAddress!.port!
func upload(_ path: String) async throws -> Int {
    var request = URLRequest(url: URL(string: "http://127.0.0.1:\(port)/\(path)")!)
    request.httpMethod = "POST"
    return (try await URLSession.shared.upload(for: request, from: Data(count: 20_000)).1 as! HTTPURLResponse).statusCode
}
let small = try await upload("small"), large = try await upload("large")
check("20 KB give 413; with body: .collect(maxSize:) on the route they are accepted", small == 413 && large == 200, "\(small) and \(large)")
await app.server.shutdown()
try await app.asyncShutdown()
let long = String(repeating: "a", count: 72)
let hash = try Bcrypt.hash(long + "one", cost: 4)
let same = try Bcrypt.verify(long + "two", created: hash)
check("Bcrypt looks at the first 72 bytes only", same, "a password that differs after 72 bytes matches: \(same)")

exit(failed ? 1 : 0)
