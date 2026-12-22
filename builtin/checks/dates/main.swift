// Checks the guidance for DateFormatter and ISO8601DateFormatter.
// Run: swift builtin/checks/dates/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

func formatter(_ format: String, locale: String = "en_US_POSIX", zone: String = "GMT") -> DateFormatter {
    let f = DateFormatter()
    f.locale = Locale(identifier: locale); f.timeZone = TimeZone(identifier: zone)!; f.dateFormat = format
    return f
}
let gmt = formatter("yyyy-MM-dd HH:mm")

// 1. Days without a midnight.
let cairo = TimeZone(identifier: "Africa/Cairo")!
let gap = formatter("yyyy-MM-dd", zone: "Africa/Cairo").date(from: "2026-04-24")
check("2026-04-24 in Cairo has no midnight, and DateFormatter gives nil", gap == nil, gap as Any)
let style = Date.ISO8601FormatStyle(timeZone: cairo).year().month().day()
let first = try Date("2026-04-24", strategy: style)
check("Date.ISO8601FormatStyle gives the first moment of the day", gmt.string(from: first) == "2026-04-23 22:00", gmt.string(from: first) + " GMT")

// 2. The locale decides calendar and digits.
let day = gmt.date(from: "2026-01-02 00:00")!
let thai = formatter("yyyy-MM-dd", locale: "th_TH").string(from: day)
let saudi = formatter("yyyy-MM-dd", locale: "ar_SA").string(from: day)
check("yyyy-MM-dd in the Thai locale gives the year 2569", thai == "2569-01-02", thai)
check("in the Saudi locale it gives another calendar and other digits", saudi == "\u{661}\u{664}\u{664}\u{667}-\u{660}\u{667}-\u{661}\u{663}", saudi)
check("en_US_POSIX gives 2026-01-02", formatter("yyyy-MM-dd").string(from: day) == "2026-01-02", formatter("yyyy-MM-dd").string(from: day))

// 3. ISO8601DateFormatter accepts either fractions or none.
let plain = ISO8601DateFormatter(), fraction = ISO8601DateFormatter()
fraction.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
let a = "2026-01-02T03:04:05Z", b = "2026-01-02T03:04:05.678Z"
check("by default it gives nil for fractions of a second", plain.date(from: a) != nil && plain.date(from: b) == nil, "date, nil")
check("with .withFractionalSeconds it gives nil without them", fraction.date(from: a) == nil && fraction.date(from: b) != nil, "nil, date")
check("on macOS 27 Date(_:strategy: .iso8601) accepts both", (try? Date(a, strategy: .iso8601)) != nil && (try? Date(b, strategy: .iso8601)) != nil, "date, date")

// 4. Days that do not exist.
let feb = plain.date(from: "2026-02-30T00:00:00Z").map(gmt.string) ?? "nil"
check("ISO8601DateFormatter turns February 30 into March 2", feb == "2026-03-02 00:00", feb)
check("DateFormatter gives nil for it", formatter("yyyy-MM-dd").date(from: "2026-02-30") == nil, "nil")

// 5. Two-digit years.
let ancient = formatter("yyyy-MM-dd").date(from: "26-02-03")
let year = ancient.map { formatter("yyyy").string(from: $0) } ?? "nil"
check("yyyy reads 26-02-03 as the year 26", year == "0026", year)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
