// Checks the guidance for Yams 6.4.1.
// Run: checks/packages/run-swift.sh yams-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import Yams

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "\(error)".split(separator: "\n").first.map(String.init) ?? "" } }

// Guessed types
let loose = try Yams.load(yaml: "country: NO\nversion: 1.10\nmode: 0755\nzip: 01234\ntime: 12:30\nday: 2026-12-21\n") as! [String: Any]
check("load turns the country code NO into false", loose["country"] as? Bool == false, loose["country"]!)
check("the version 1.10 becomes the Double 1.1", loose["version"] as? Double == 1.1, loose["version"]!)
check("0755 and 01234 are read as octal", loose["mode"] as? Int == 493 && loose["zip"] as? Int == 668, [loose["mode"]!, loose["zip"]!])
check("12:30 becomes the Int 750 (base 60)", loose["time"] as? Int == 750, loose["time"]!)
check("a date becomes a Date, not a String", loose["day"] is Date, type(of: loose["day"]!))
struct Config: Codable, Equatable { var country, version, zip, time: String }
let typed = try YAMLDecoder().decode(Config.self, from: "country: NO\nversion: 1.10\nzip: 01234\ntime: 12:30\n")
check("YAMLDecoder with String fields keeps the text", typed == Config(country: "NO", version: "1.10", zip: "01234", time: "12:30"), typed)
let encoded = try YAMLEncoder().encode(typed)
check("YAMLEncoder quotes such strings, so they read back as strings", (try Yams.load(yaml: encoded) as! [String: Any]).values.allSatisfy { $0 is String }, encoded.replacingOccurrences(of: "\n", with: " | "))
struct Mode: Codable { var mode: Int }
let mode = try YAMLDecoder().decode(Mode.self, from: "mode: 0755\n").mode
check("an Int field still reads 0755 as octal", mode == 493, mode)

// Several documents
let two = "a: 1\n---\na: 2\n"
let single = message { try Yams.load(yaml: two) as Any }
check("load throws when the text has two documents", !single.hasPrefix("no error"), single)
var sequence = try Yams.load_all(yaml: "a: 1\n---\na: [\n---\na: 3\n")
var count = 0
while sequence.next() != nil { count += 1 }
check("load_all ends at a broken document without throwing; only .error tells", count == 1 && sequence.error != nil, "\(count) document, error set: \(sequence.error != nil)")
let throwing = message { try YAMLDecoder().decodeAll([String: Int].self, from: "a: 1\n---\na: [\n") }
check("YAMLDecoder.decodeAll throws for it", !throwing.hasPrefix("no error"), throwing)

// Aliases
var bomb = "a0: &a0 [x, x, x, x, x, x, x, x, x]\n"
for level in 1...5 { bomb += "a\(level): &a\(level) [" + Array(repeating: "*a\(level - 1)", count: 9).joined(separator: ", ") + "]\n" }
func leaves(_ value: Any) -> Int { (value as? [Any])?.reduce(0) { $0 + leaves($1) } ?? 1 }
let expanded = leaves((try Yams.load(yaml: bomb) as! [String: Any])["a5"]!)
check("aliases are expanded without a limit: \(bomb.utf8.count) bytes give 9^6 values", expanded == 531_441, "\(expanded) values")

// Empty input and duplicates
let empty = message { try Yams.load(yaml: "# only a comment\n") as Any }
check("an empty file loads as nil, not as an empty mapping", empty == "no error: nil", empty)
let duplicate = message { try Yams.load(yaml: "a: 1\na: 2\n") as Any }
check("a repeated key throws", !duplicate.hasPrefix("no error"), duplicate)
struct Strict: Codable { var timeout: Int? }
let typo = try YAMLDecoder().decode(Strict.self, from: "timeuot: 5\n")
check("an unknown key is ignored, so a misspelled option has no effect", typo.timeout == nil, typo)

exit(failed ? 1 : 0)
