// Checks the guidance for AppAuth 3.1.0. A URLProtocol stands in for the provider.
// Run: checks/packages/run-swift.sh appauth-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import AppAuthCore
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

/// Answers token requests with the next prepared response, and records what was asked.
final class Provider: URLProtocol {
    nonisolated(unsafe) static var answers: [[String: Any]] = []
    nonisolated(unsafe) static var requests: [String] = []
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        var body = Data()
        if let stream = request.httpBodyStream {
            stream.open()
            var buffer = [UInt8](repeating: 0, count: 4096)
            while case let count = stream.read(&buffer, maxLength: buffer.count), count > 0 { body.append(contentsOf: buffer[..<count]) }
        }
        Self.requests.append(String(decoding: body, as: UTF8.self))
        guard !Self.answers.isEmpty else { client?.urlProtocol(self, didFailWithError: URLError(.notConnectedToInternet)); return }
        let answer = Self.answers.removeFirst()
        let response = HTTPURLResponse(url: request.url!, statusCode: answer["error"] == nil ? 200 : 400, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: try! JSONSerialization.data(withJSONObject: answer))
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}
let sessionConfiguration = URLSessionConfiguration.ephemeral
sessionConfiguration.protocolClasses = [Provider.self]
OIDURLSessionProvider.setSession(URLSession(configuration: sessionConfiguration))

func base64URL(_ data: Data) -> String { data.base64EncodedString().replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "") }
/// An ID token signed by nobody.
func idToken(issuer: String = "https://id.example.com", nonce: String?) -> String {
    let now = Int(Date().timeIntervalSince1970)
    var claims: [String: Any] = ["iss": issuer, "aud": "client", "sub": "someone", "iat": now, "exp": now + 600]
    claims["nonce"] = nonce
    let parts = [["alg": "RS256", "kid": "x"], claims].map { base64URL(try! JSONSerialization.data(withJSONObject: $0)) }
    return parts.joined(separator: ".") + "." + base64URL(Data("not a signature".utf8))
}
let endpoint = URL(string: "https://id.example.com/token")!
func signIn(issuer: String?) -> OIDAuthorizationResponse {
    let configuration = OIDServiceConfiguration(authorizationEndpoint: URL(string: "https://id.example.com/auth")!, tokenEndpoint: endpoint, issuer: issuer.map { URL(string: $0)! })
    let request = OIDAuthorizationRequest(configuration: configuration, clientId: "client", scopes: ["openid"], redirectURL: URL(string: "app:/cb")!, responseType: OIDResponseTypeCode, additionalParameters: nil)
    return OIDAuthorizationResponse(request: request, parameters: ["code": "c" as NSString, "state": request.state! as NSString])
}
func exchange(_ response: OIDAuthorizationResponse, original: Bool) async -> (OIDTokenResponse?, String) {
    await withCheckedContinuation { done in
        let finish: (OIDTokenResponse?, Error?) -> Void = { done.resume(returning: ($0, $1.map { $0.localizedDescription } ?? "accepted")) }
        let request = response.tokenExchangeRequest()!
        if original { OIDAuthorizationService.perform(request, originalAuthorizationResponse: response, callback: finish) } else { OIDAuthorizationService.perform(request, callback: finish) }
    }
}
func tokens(_ id: String, access: String = "a1", refresh: String = "r1", expires: Int = 3600) -> [String: Any] {
    ["access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": expires, "id_token": id]
}

// ID token
let response = signIn(issuer: "https://id.example.com")
Provider.answers = [tokens(idToken(nonce: response.request.nonce))]
let unsigned = await exchange(response, original: true)
check("the ID token's signature isn't checked: a token with a made-up one is accepted", unsigned.0 != nil, unsigned.1)
Provider.answers = [tokens(idToken(nonce: "another sign-in"))]
let withoutOriginal = await exchange(response, original: false).1
check("perform(_:callback:) can't check the nonce: a token from another sign-in is accepted", withoutOriginal == "accepted", withoutOriginal)
Provider.answers = [tokens(idToken(nonce: "another sign-in"))]
let withOriginal = await exchange(response, original: true).1
check("perform(_:originalAuthorizationResponse:callback:) refuses it", withOriginal == "Nonce mismatch", withOriginal)
let handmade = signIn(issuer: nil)
Provider.answers = [tokens(idToken(issuer: "https://other.example", nonce: handmade.request.nonce))]
let noIssuer = await exchange(handmade, original: true).1
check("a configuration built from two endpoints without issuer: accepts a token of any issuer", noIssuer == "accepted", noIssuer)
Provider.answers = [tokens(idToken(issuer: "https://other.example", nonce: response.request.nonce))]
let withIssuer = await exchange(response, original: true).1
check("with issuer: it is refused", withIssuer == "Issuer mismatch", withIssuer)

let document = try OIDServiceDiscovery(dictionary: [
    "issuer": "https://id.example.com", "authorization_endpoint": "https://id.example.com/auth", "token_endpoint": endpoint.absoluteString, "jwks_uri": "https://id.example.com/keys",
    "response_types_supported": ["code"], "subject_types_supported": ["public"], "id_token_signing_alg_values_supported": ["RS256"],
])
let discovered = OIDServiceConfiguration(discoveryDocument: document).issuer
check("a configuration from discovery has the issuer", discovered?.absoluteString == "https://id.example.com", discovered as Any)

// State
func archive(_ state: OIDAuthState) -> Data { try! NSKeyedArchiver.archivedData(withRootObject: state, requiringSecureCoding: true) }
func restore(_ data: Data) -> OIDAuthState { try! NSKeyedUnarchiver.unarchivedObject(ofClass: OIDAuthState.self, from: data)! }
func action(_ state: OIDAuthState) async -> (token: String?, error: String?) {
    await withCheckedContinuation { done in state.performAction { access, _, error in done.resume(returning: (access, error.map { ($0 as NSError).localizedDescription })) } }
}
final class Saver: NSObject, OIDAuthStateChangeDelegate {
    var saved: Data?
    func didChange(_ state: OIDAuthState) { saved = archive(state) }
}
Provider.answers = [tokens(idToken(nonce: response.request.nonce), expires: 1)]
let state = OIDAuthState(authorizationResponse: response, tokenResponse: await exchange(response, original: true).0!)
let savedAtSignIn = archive(state)
let saver = Saver()
state.stateChangeDelegate = saver
Provider.answers = [tokens(idToken(nonce: nil), access: "a2", refresh: "r2", expires: 1)]
let fresh = await action(state)
check("performAction refreshes an expired access token", fresh.token == "a2", fresh)
check("the provider may rotate the refresh token: what you saved at sign-in still has the old one", restore(savedAtSignIn).refreshToken == "r1" && state.refreshToken == "r2", "saved \(restore(savedAtSignIn).refreshToken!), now \(state.refreshToken!)")
check("saving in stateChangeDelegate's didChange gets the new one", saver.saved.map { restore($0).refreshToken == "r2" } == true, saver.saved.map { restore($0).refreshToken! } ?? "nothing saved")
check("the delegate isn't part of the archive: set it again after restoring", restore(saver.saved!).stateChangeDelegate == nil, "\(restore(saver.saved!).stateChangeDelegate as Any)")

// Failure
Provider.answers = []
let offline = await action(state)
check("when the refresh fails, performAction passes the expired token together with the error", offline.token == "a2" && offline.error != nil, offline.token.map { "token \($0) and an error: \(offline.error != nil)" } ?? "no token")
check("isAuthorized stays true for an expired token", state.isAuthorized, state.isAuthorized)
Provider.answers = [["error": "invalid_grant"]]
_ = await action(state)
check("it becomes false when the provider refuses the refresh token", !state.isAuthorized, state.isAuthorized)

exit(failed ? 1 : 0)
