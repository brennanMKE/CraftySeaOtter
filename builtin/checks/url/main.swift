// Checks the guidance for URLComponents and URL.
// Run: swift builtin/checks/url/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

// 1. Plus signs.
var c = URLComponents(string: "https://api.example/search")!
c.queryItems = [URLQueryItem(name: "q", value: "a+b & c")]
check("queryItems leaves + as it is", c.url!.absoluteString == "https://api.example/search?q=a+b%20%26%20c", c.url!)
let appended = URL(string: "https://api.example/search")!.appending(queryItems: [URLQueryItem(name: "q", value: "a+b")])
check("so does appending(queryItems:)", appended.query() == "q=a+b", appended)
c.percentEncodedQuery = c.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
check("replacing + in percentEncodedQuery fixes it", c.url!.absoluteString == "https://api.example/search?q=a%2Bb%20%26%20c", c.url!)

// 2. Reading form-encoded queries.
let form = "https://api.example/?q=a+b%2Bc"
var r = URLComponents(string: form)!
check("reading queryItems does not turn + into a space", r.queryItems![0].value == "a+b+c", r.queryItems![0].value!)
r.percentEncodedQuery = r.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%20")
check("replacing + with %20 first does", r.queryItems![0].value == "a b+c", r.queryItems![0].value!)

// 3. Relative URLs.
let base = URL(string: "https://api.example/api/v1")!
let users = URL(string: "users", relativeTo: base)!.absoluteString
check("URL(string:relativeTo:) drops the last part of a base without a slash", users == "https://api.example/api/users", users)
let other = URL(string: "//evil.example/x", relativeTo: base)!.absoluteString
check("a string that starts with // replaces the host", other == "https://evil.example/x", other)
let absolute = URL(string: "https://evil.example/x", relativeTo: base)!.absoluteString
check("so does a string with a scheme", absolute == "https://evil.example/x", absolute)
let joined = base.appending(path: "users").absoluteString
check("appending(path:) keeps the base", joined == "https://api.example/api/v1/users", joined)

// 4. Path pieces from users.
let up = base.appending(path: "../admin").absoluteString
check("appending(path:) keeps ..", up == "https://api.example/api/v1/../admin", up)
let component = base.appending(component: "../admin").absoluteString
check("appending(component:) encodes the slash", component == "https://api.example/api/v1/..%2Fadmin", component)
let twice = base.appending(path: "a%20b").absoluteString
check("appending(path:) encodes an encoded string again", twice == "https://api.example/api/v1/a%2520b", twice)

// 5. URL(string:) is not a validator.
let loose = URL(string: "not a url")
check("URL(string:) accepts and encodes free text", loose?.absoluteString == "not%20a%20url", loose as Any)
let strict = URL(string: "not a url", encodingInvalidCharacters: false)
check("with encodingInvalidCharacters: false it gives nil", strict == nil, strict as Any)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
