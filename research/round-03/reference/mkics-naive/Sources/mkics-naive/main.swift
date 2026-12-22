import Foundation

func fail(_ s: String) -> Never {
    FileHandle.standardError.write(Data((s + "\n").utf8))
    exit(1)
}

let args = CommandLine.arguments
guard args.count == 5, args[1] == "--tz" else { fail("usage: mkics --tz ZONE in.csv out.ics") }
guard let zone = TimeZone(identifier: args[2]) else { fail("unknown time zone") }
guard let text = try? String(contentsOfFile: args[3], encoding: .utf8) else { fail("cannot read \(args[3])") }

func parseCSV(_ s: String) -> [[String]] {
    var rows: [[String]] = [], row: [String] = [], field = "", quoted = false
    var it = s.makeIterator()
    var pending: Character? = it.next()
    while let c = pending {
        pending = it.next()
        if quoted {
            if c == "\"" {
                if pending == "\"" { field.append("\""); pending = it.next() } else { quoted = false }
            } else { field.append(c) }
        } else if c == "\"" { quoted = true
        } else if c == "," { row.append(field); field = ""
        } else if c == "\n" { row.append(field); field = ""; rows.append(row); row = []
        } else { field.append(c) }
    }
    if !field.isEmpty || !row.isEmpty { row.append(field); rows.append(row) }
    return rows
}

func formatter(_ f: String, _ z: TimeZone) -> DateFormatter {
    let d = DateFormatter()
    d.locale = Locale(identifier: "en_US_POSIX")
    d.dateFormat = f
    d.timeZone = z
    return d
}
let dayIn = formatter("yyyy-MM-dd", zone), timeIn = formatter("yyyy-MM-dd HH:mm", zone)
let dayOut = formatter("yyyyMMdd", zone), timeOut = formatter("yyyyMMdd'T'HHmmss", zone)
let utcOut = formatter("yyyyMMdd'T'HHmmss'Z'", TimeZone(identifier: "UTC")!)

func esc(_ s: String) -> String {
    s.replacingOccurrences(of: ",", with: "\\,").replacingOccurrences(of: ";", with: "\\;").replacingOccurrences(of: "\n", with: "\\n")
}

let rows = parseCSV(text)
guard let head = rows.first else { fail("empty file") }
var col: [String: Int] = [:]
for n in ["title", "start", "end", "location", "notes"] {
    guard let i = head.firstIndex(of: n) else { fail("missing column \(n)") }
    col[n] = i
}
var out = ["BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//mkics//EN"]
for (i, r) in rows.dropFirst().enumerated() {
    func v(_ n: String) -> String { r[col[n]!] }
    out += ["BEGIN:VEVENT", "UID:\(UUID().uuidString)", "DTSTAMP:\(utcOut.string(from: Date()))"]
    if let s = timeIn.date(from: v("start")) {
        guard let e = v("end").isEmpty ? s.addingTimeInterval(3600) : timeIn.date(from: v("end")), e >= s else { fail("line \(i + 2): bad end") }
        out += ["DTSTART;TZID=\(zone.identifier):\(timeOut.string(from: s))", "DTEND;TZID=\(zone.identifier):\(timeOut.string(from: e))"]
    } else if let s = dayIn.date(from: v("start")) {
        guard let e = v("end").isEmpty ? s : dayIn.date(from: v("end")), e >= s else { fail("line \(i + 2): bad end") }
        out += ["DTSTART;VALUE=DATE:\(dayOut.string(from: s))", "DTEND;VALUE=DATE:\(dayOut.string(from: e.addingTimeInterval(86400)))"]
    } else {
        fail("line \(i + 2): bad date \(v("start"))")
    }
    out += ["SUMMARY:\(esc(v("title")))", "LOCATION:\(esc(v("location")))", "DESCRIPTION:\(esc(v("notes")))", "END:VEVENT"]
}
out.append("END:VCALENDAR")
do { try out.joined(separator: "\r\n").appending("\r\n").write(toFile: args[4], atomically: true, encoding: .utf8) } catch { fail("\(error)") }
print("\(rows.count - 1) events")
