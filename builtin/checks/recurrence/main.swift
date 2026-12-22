// Checks each claim in the guidance for Calendar.RecurrenceRule.
// Run: swift builtin/checks/recurrence/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: String) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

var cal = Calendar(identifier: .gregorian)
cal.timeZone = TimeZone(identifier: "America/New_York")!
cal.locale = Locale(identifier: "en_US")

func day(_ y: Int, _ m: Int, _ d: Int, _ h: Int = 9, _ min: Int = 0) -> Date {
    cal.date(from: DateComponents(year: y, month: m, day: d, hour: h, minute: min))!
}
func show(_ dates: [Date]) -> String {
    let f = DateFormatter()
    f.calendar = cal; f.timeZone = cal.timeZone
    f.locale = Locale(identifier: "en_US_POSIX"); f.dateFormat = "yyyy-MM-dd HH:mm"
    return dates.map(f.string).joined(separator: ", ")
}

// 1. Lazy sequence: an endless rule can be read with prefix.
do {
    let r = Calendar.RecurrenceRule(calendar: cal, frequency: .daily)
    let got = show(Array(r.recurrences(of: day(2026, 1, 1)).prefix(3)))
    check("recurrences(of:) on an endless rule can be read with prefix",
          got == "2026-01-01 09:00, 2026-01-02 09:00, 2026-01-03 09:00", got)
}

// 2. afterOccurrences counts from the start of the range.
do {
    let r = Calendar.RecurrenceRule(calendar: cal, frequency: .daily, end: .afterOccurrences(3))
    let start = day(2026, 1, 1)
    let range = day(2026, 1, 3, 0)..<day(2026, 2, 1, 0)
    let ranged = show(Array(r.recurrences(of: start, in: range)))
    let filtered = show(r.recurrences(of: start).filter(range.contains))
    check("with in:, afterOccurrences(3) counts from the range start",
          ranged == "2026-01-03 09:00, 2026-01-04 09:00, 2026-01-05 09:00", ranged)
    check("iterating without a range and filtering respects the count",
          filtered == "2026-01-03 09:00", filtered)
}

// 3. The default matching policy moves missing days; strict skips them.
do {
    let start = day(2026, 1, 31)
    let r = Calendar.RecurrenceRule(calendar: cal, frequency: .monthly)
    let s = Calendar.RecurrenceRule(calendar: cal, frequency: .monthly, matchingPolicy: .strict)
    let moved = show(Array(r.recurrences(of: start).prefix(3)))
    let strict = show(Array(s.recurrences(of: start).prefix(3)))
    check("by default, monthly on the 31st lands on March 1",
          moved.contains("2026-03-01 09:00"), moved)
    check("with .strict, months without a 31st are skipped",
          strict == "2026-01-31 09:00, 2026-03-31 09:00, 2026-05-31 09:00", strict)
}

// 4. Strict drops a time skipped by daylight saving (2026-03-08 02:30 in New York).
do {
    let start = day(2026, 3, 7, 2, 30)
    let s = Calendar.RecurrenceRule(calendar: cal, frequency: .daily, matchingPolicy: .strict)
    let r = Calendar.RecurrenceRule(calendar: cal, frequency: .daily)
    let strict = show(Array(s.recurrences(of: start).prefix(2)))
    let dflt = show(Array(r.recurrences(of: start).prefix(2)))
    check("with .strict, 02:30 on the spring-forward day is dropped",
          strict == "2026-03-07 02:30, 2026-03-09 02:30", strict)
    print("note default policy on that day: \(dflt)")
}

// 5. Negative setPositions with plain weekdays: last workday of each month.
do {
    let r = Calendar.RecurrenceRule(
        calendar: cal, frequency: .monthly,
        weekdays: [.every(.monday), .every(.tuesday), .every(.wednesday), .every(.thursday), .every(.friday)],
        setPositions: [-1])
    let got = show(Array(r.recurrences(of: day(2026, 1, 30)).prefix(3)))
    check("setPositions [-1] with plain weekdays misses the last workday of February 2026 (Feb 27)",
          !got.contains("2026-02-27"), got)
}

// 6. The week start comes from calendar.firstWeekday.
do {
    func run(_ first: Int) -> String {
        var c = cal; c.firstWeekday = first
        let r = Calendar.RecurrenceRule(calendar: c, frequency: .weekly, interval: 2,
                                        weekdays: [.every(.tuesday), .every(.sunday)])
        return show(Array(r.recurrences(of: day(1997, 8, 5)).prefix(4)))
    }
    let sunday = run(1), monday = run(2)
    // RFC 5545 section 3.8.5.3 gives these dates for WKST=MO and WKST=SU.
    check("firstWeekday = 2 gives the RFC 5545 dates for WKST=MO",
          monday == "1997-08-05 09:00, 1997-08-10 09:00, 1997-08-19 09:00, 1997-08-24 09:00", monday)
    check("firstWeekday = 1 gives the RFC 5545 dates for WKST=SU",
          sunday == "1997-08-05 09:00, 1997-08-17 09:00, 1997-08-19 09:00, 1997-08-31 09:00", sunday)
    let first = Calendar(identifier: .gregorian).firstWeekday
    print("note a new Gregorian calendar here has firstWeekday \(first)")
}

// 7. No parser for RRULE text or iCalendar files.
do {
    let xcrun = Process()
    let pipe = Pipe()
    xcrun.executableURL = URL(filePath: "/usr/bin/xcrun")
    xcrun.arguments = ["--sdk", "macosx", "--show-sdk-path"]
    xcrun.standardOutput = pipe
    try xcrun.run()
    let sdk = String(decoding: pipe.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        .trimmingCharacters(in: .whitespacesAndNewlines)
    let framework = URL(filePath: sdk + "/System/Library/Frameworks/Foundation.framework")
    let fm = FileManager.default
    let files = try fm.contentsOfDirectory(at: framework.appending(path: "Modules/Foundation.swiftmodule").resolvingSymlinksInPath(), includingPropertiesForKeys: nil)
        .filter { $0.pathExtension == "swiftinterface" }
        + fm.contentsOfDirectory(at: framework.appending(path: "Headers").resolvingSymlinksInPath(), includingPropertiesForKeys: nil)
    var hits: Set<String> = []
    var sawType = false
    for file in files {
        let text = try String(contentsOf: file, encoding: .utf8).lowercased()
        sawType = sawType || text.contains("struct recurrencerule")
        for word in ["rrule", "icalendar", "vevent", "5545"] where text.contains(word) { hits.insert(word) }
    }
    check("Foundation's public interface names no RRULE or iCalendar parser", sawType && hits.isEmpty, "\(hits.sorted())")
}

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
