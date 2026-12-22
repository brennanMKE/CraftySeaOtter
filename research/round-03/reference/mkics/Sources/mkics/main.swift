import CryptoKit
import Foundation

struct Failure: Error, CustomStringConvertible {
    let description: String
    init(_ text: String) { description = text }
}

struct Row { let line: Int; let fields: [String] }

/// RFC 4180 reader on Unicode scalars, because Swift treats "\r\n" as a single Character.
func readCSV(_ text: String) throws -> [Row] {
    var rows: [Row] = [], fields: [String] = [], field = String.UnicodeScalarView()
    var quoted = false, line = 1, start = 1
    var scalars = Array(text.unicodeScalars)
    if scalars.first == "\u{FEFF}" { scalars.removeFirst() }
    func endField() { fields.append(String(field)); field = .init() }
    func endRow() {
        endField()
        if fields != [""] { rows.append(Row(line: start, fields: fields)) }
        fields = []
    }
    var i = 0
    while i < scalars.count {
        let c = scalars[i]
        i += 1
        if c == "\n" || (c == "\r" && !(i < scalars.count && scalars[i] == "\n")) { line += 1 }
        if quoted {
            if c != "\"" {
                field.append(c)
            } else if i < scalars.count, scalars[i] == "\"" {
                field.append(c)
                i += 1
            } else {
                quoted = false
            }
            continue
        }
        switch c {
        case "\"" where field.isEmpty: quoted = true
        case ",": endField()
        case "\r" where i < scalars.count && scalars[i] == "\n": break
        case "\n", "\r":
            endRow()
            start = line
        default: field.append(c)
        }
    }
    if quoted { throw Failure("line \(start): a quote is never closed") }
    if !field.isEmpty || !fields.isEmpty { endRow() }
    return rows
}

enum Moment {
    case day(Date)
    case time(Date)
    var date: Date { switch self { case .day(let d), .time(let d): d } }
    var isDay: Bool { if case .day = self { true } else { false } }
}

struct Clock {
    var local = Calendar(identifier: .gregorian)
    var utc = Calendar(identifier: .gregorian)

    init(zone: TimeZone) {
        local.timeZone = zone
        utc.timeZone = TimeZone(identifier: "UTC")!
    }

    func parse(_ text: String) throws -> Moment {
        let bad = Failure("\"\(text)\" is not a date like 2025-03-04 or a date and time like 2025-03-04 09:00")
        guard let m = text.wholeMatch(of: /([0-9]{4})-([0-9]{2})-([0-9]{2})(?: +([0-9]{1,2}):([0-9]{2})(?::([0-9]{2}))?)?/) else { throw bad }
        let day = DateComponents(year: Int(m.1), month: Int(m.2), day: Int(m.3))
        guard day.isValidDate(in: utc), let midnight = utc.date(from: day) else { throw bad }
        guard let hour = m.4.flatMap({ Int($0) }) else { return .day(midnight) }
        let minute = Int(m.5!)!, second = m.6.flatMap { Int($0) } ?? 0
        guard hour < 24, minute < 60, second < 60 else { throw bad }
        var parts = day
        (parts.hour, parts.minute, parts.second) = (hour, minute, second)
        guard let date = local.date(from: parts) else { throw bad }
        let back = local.dateComponents([.hour, .minute], from: date)
        guard back.hour == hour, back.minute == minute else {
            throw Failure("\(text) does not exist; the clocks go forward then")
        }
        return .time(date)
    }

    func stamp(_ m: Moment) -> String {
        let c = utc.dateComponents([.year, .month, .day, .hour, .minute, .second], from: m.date)
        let day = String(format: "%04d%02d%02d", c.year!, c.month!, c.day!)
        return m.isDay ? day : day + String(format: "T%02d%02d%02dZ", c.hour!, c.minute!, c.second!)
    }
}

func escape(_ text: String) -> String {
    var out = String.UnicodeScalarView()
    for c in text.replacing("\r\n", with: "\n").unicodeScalars {
        switch c {
        case "\\", ",", ";": out.append("\\"); out.append(c)
        case "\n", "\r": out.append("\\"); out.append("n")
        case _ where c.value < 0x20 && c != "\t": break // not allowed in iCalendar
        default: out.append(c)
        }
    }
    return String(out)
}

/// Lines of at most 75 bytes, never splitting a character.
func fold(_ line: String) -> String {
    var out = "", room = 75
    for c in line.unicodeScalars {
        let size = String(c).utf8.count
        if size > room {
            out += "\r\n "
            room = 74
        }
        out.unicodeScalars.append(c)
        room -= size
    }
    return out + "\r\n"
}

func calendar(_ rows: [Row], _ clock: Clock) throws -> (String, Int) {
    guard let header = rows.first else { throw Failure("the CSV file is empty") }
    let names = header.fields.map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
    var column: [String: Int] = [:]
    for name in ["title", "start", "end", "location", "notes"] {
        guard let i = names.firstIndex(of: name) else { throw Failure("line 1: there is no column \"\(name)\"") }
        column[name] = i
    }
    let now = clock.stamp(.time(Date()))
    var lines = ["BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//mkics//mkics 1.0//EN", "CALSCALE:GREGORIAN"]
    var seen: [String: Int] = [:], count = 0
    for row in rows.dropFirst() {
        func value(_ name: String) -> String { column[name]! < row.fields.count ? row.fields[column[name]!] : "" }
        if row.fields.allSatisfy({ $0.trimmingCharacters(in: .whitespaces).isEmpty }) { continue }
        do {
            let start = try clock.parse(value("start").trimmingCharacters(in: .whitespaces))
            let endText = value("end").trimmingCharacters(in: .whitespaces)
            var end = start
            if !endText.isEmpty {
                end = try clock.parse(endText)
                guard end.isDay == start.isDay else { throw Failure("start and end must both have a time, or neither") }
                guard end.date >= start.date else { throw Failure("the end is before the start") }
            } else if !start.isDay {
                end = .time(start.date.addingTimeInterval(3600))
            }
            if end.isDay { end = .day(end.date.addingTimeInterval(86400)) } // DTEND is exclusive; these days are in UTC

            // The same event always gets the same id, wherever it is in the file.
            let key = [value("title"), clock.stamp(start), clock.stamp(end), value("location"), value("notes")]
            let digest = SHA256.hash(data: try JSONEncoder().encode(key)).prefix(16).map { String(format: "%02x", $0) }.joined()
            seen[digest, default: 0] += 1
            let uid = seen[digest]! == 1 ? digest : "\(digest)-\(seen[digest]!)"

            let kind = start.isDay ? ";VALUE=DATE" : ""
            lines += ["BEGIN:VEVENT", "UID:\(uid)@mkics", "DTSTAMP:\(now)", "DTSTART\(kind):\(clock.stamp(start))",
                      "DTEND\(kind):\(clock.stamp(end))", "SUMMARY:\(escape(value("title")))"]
            if !value("location").isEmpty { lines.append("LOCATION:\(escape(value("location")))") }
            if !value("notes").isEmpty { lines.append("DESCRIPTION:\(escape(value("notes")))") }
            lines.append("END:VEVENT")
            count += 1
        } catch let error as Failure {
            throw Failure("line \(row.line): \(error)")
        }
    }
    lines.append("END:VCALENDAR")
    return (lines.map(fold).joined(), count)
}

func run() throws {
    let args = CommandLine.arguments
    guard args.count == 5, args[1] == "--tz" else { throw Failure("usage: mkics --tz ZONE events.csv events.ics") }
    guard TimeZone.knownTimeZoneIdentifiers.contains(args[2]) || args[2] == "UTC", let zone = TimeZone(identifier: args[2]) else {
        throw Failure("unknown time zone \(args[2])")
    }
    let text = try String(contentsOf: URL(fileURLWithPath: args[3]), encoding: .utf8)
    let (result, count) = try calendar(readCSV(text), Clock(zone: zone))
    try Data(result.utf8).write(to: URL(fileURLWithPath: args[4]), options: .atomic)
    print("\(count) events")
}

do {
    try run()
} catch {
    let text = (error as? Failure)?.description ?? error.localizedDescription
    FileHandle.standardError.write(Data("mkics: \(text)\n".utf8))
    exit(1)
}
