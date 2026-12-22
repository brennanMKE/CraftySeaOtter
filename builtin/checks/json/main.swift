// Checks the guidance for JSONDecoder and JSONEncoder.
// Run: swift builtin/checks/json/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

func json(_ value: some Encodable, _ e: JSONEncoder = JSONEncoder()) throws -> String { String(decoding: try e.encode(value), as: UTF8.self) }

// 1. Acronyms and convertFromSnakeCase.
struct Plain: Codable { var avatarURL: String?; var userID: String? }
struct Mapped: Codable {
    var avatarURL: String?; var userID: String?
    enum CodingKeys: String, CodingKey { case avatarURL = "avatarUrl", userID = "userId" }
}
let snake = JSONDecoder()
snake.keyDecodingStrategy = .convertFromSnakeCase
let user = Data(#"{"avatar_url":"a","user_id":"7"}"#.utf8)
let plain = try snake.decode(Plain.self, from: user)
check("avatar_url and user_id leave avatarURL and userID nil, without an error", plain.avatarURL == nil && plain.userID == nil, plain)
let mapped = try snake.decode(Mapped.self, from: user)
check("raw values avatarUrl and userId fix it", mapped.avatarURL == "a" && mapped.userID == "7", "\(mapped.avatarURL!), \(mapped.userID!)")

// 2. Dictionary keys.
enum Size: String, Codable { case small }
enum KeySize: String, Codable, CodingKeyRepresentable { case small }
let array = try json([Size.small: 1])
check("a dictionary with enum keys encodes as an array", array == #"["small",1]"#, array)
let object = try json([KeySize.small: 1])
check("with CodingKeyRepresentable it encodes as an object", object == #"{"small":1}"#, object)
let uuid = try json([UUID(uuidString: "00000000-0000-0000-0000-000000000000")!: 1])
check("UUID keys give an array too", uuid.hasPrefix("["), uuid)

// 3. .iso8601 dates.
struct Event: Codable { var at: Date }
let d = JSONDecoder(), e = JSONEncoder()
d.dateDecodingStrategy = .iso8601; e.dateEncodingStrategy = .iso8601
func at(_ s: String) -> Date? { (try? d.decode(Event.self, from: Data(#"{"at":"\#(s)"}"#.utf8)))?.at }
let out = try json(Event(at: Date(timeIntervalSince1970: 1.678)), e)
check(".iso8601 encoding drops fractions of a second", out == #"{"at":"1970-01-01T00:00:01Z"}"#, out)
check("on macOS 27 .iso8601 decoding accepts fractions", at("1970-01-01T00:00:01.500Z")?.timeIntervalSince1970 == 1.5, at("1970-01-01T00:00:01.500Z") as Any)
check(".iso8601 decoding turns February 30 into March 2", at("2026-02-30T00:00:00Z") == at("2026-03-02T00:00:00Z") && at("2026-03-02T00:00:00Z") != nil, at("2026-02-30T00:00:00Z") as Any)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
