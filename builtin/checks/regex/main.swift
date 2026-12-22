// Checks the guidance for Swift regular expressions and strings.
// Run: swift builtin/checks/regex/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation
import RegexBuilder

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

// 1. CRLF is one Character.
let text = "a\r\nb\r\nc"
check(#"split(separator: "\n") does not split CRLF text"#, text.split(separator: "\n").count == 1, text.split(separator: "\n").count)
check(#"contains("\n") is false for it"#, !text.contains("\n"), text.contains("\n"))
check(#"the regex \n does not match in it"#, text.matches(of: #/\n/#).isEmpty, text.matches(of: #/\n/#).count)
check(#"the regex \r?\n does not either"#, text.matches(of: #/\r?\n/#).isEmpty, text.matches(of: #/\r?\n/#).count)
check(#"split(whereSeparator: \.isNewline) works"#, text.split(whereSeparator: \.isNewline) == ["a", "b", "c"], text.split(whereSeparator: \.isNewline))
check(#"the regex \R works"#, text.matches(of: #/\R/#).count == 2, text.matches(of: #/\R/#).count)

// 2. Digits.
let arabic = "\u{663}\u{664}"
check(#"\d matches digits that Int() refuses"#, arabic.wholeMatch(of: #/\d+/#) != nil && Int(arabic) == nil, "match, nil")
check(#"asciiOnlyDigits() or [0-9] does not"#, arabic.wholeMatch(of: #/\d+/#.asciiOnlyDigits()) == nil && arabic.wholeMatch(of: #/[0-9]+/#) == nil, "no match")

check(".digit in RegexBuilder matches them as well", arabic.wholeMatch(of: Regex { OneOrMore(.digit) }) != nil, "match")

// 3. The end anchor.
let ns = try NSRegularExpression(pattern: "^[a-z]+$")
let line = "admin\n"
let whole = NSRange(line.startIndex..., in: line)
check(#"$ in NSRegularExpression matches before a final newline"#, ns.firstMatch(in: line, range: whole) != nil, "match")
check(#"wholeMatch(of:) refuses it"#, line.wholeMatch(of: #/[a-z]+/#) == nil, "no match")

let strict = try NSRegularExpression(pattern: "^[a-z]+\\z")
check(#"\z refuses it in NSRegularExpression too"#, strict.firstMatch(in: line, range: whole) == nil, "no match")

// 4. Backtracking.
func time(_ n: Int) -> Duration {
    let s = String(repeating: "a", count: n) + "b"
    return ContinuousClock().measure { _ = s.wholeMatch(of: #/(a+)+/#) }
}
let ten = time(10), sixteen = time(16)
check(#"(a+)+ on 6 more characters takes more than 20 times as long"#, sixteen > ten * 20, "more than 20 times")

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
