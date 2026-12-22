import Foundation
import SQLite3

func fail(_ s: String) -> Never {
    FileHandle.standardError.write(Data((s + "\n").utf8))
    exit(1)
}

let args = CommandLine.arguments
guard args.count >= 4, args[1] == "--db" else { fail("usage: stockroom --db FILE COMMAND ...") }
nonisolated(unsafe) var db: OpaquePointer?
guard sqlite3_open(args[2], &db) == SQLITE_OK else { fail("cannot open database") }
let transient = unsafeBitCast(-1, to: sqlite3_destructor_type.self)

@discardableResult
func query(_ sql: String, _ params: [String] = []) -> [[String]] {
    var st: OpaquePointer?
    guard sqlite3_prepare_v2(db, sql, -1, &st, nil) == SQLITE_OK else { fail(String(cString: sqlite3_errmsg(db))) }
    defer { sqlite3_finalize(st) }
    for (i, p) in params.enumerated() { sqlite3_bind_text(st, Int32(i + 1), p, -1, transient) }
    var rows: [[String]] = []
    var rc = sqlite3_step(st)
    while rc == SQLITE_ROW {
        rows.append((0..<sqlite3_column_count(st)).map { String(cString: sqlite3_column_text(st, $0)) })
        rc = sqlite3_step(st)
    }
    if rc != SQLITE_DONE { fail(String(cString: sqlite3_errmsg(db))) }
    return rows
}

query("CREATE TABLE IF NOT EXISTS items (sku TEXT PRIMARY KEY, name TEXT, qty INTEGER)")
query("CREATE TABLE IF NOT EXISTS history (id INTEGER PRIMARY KEY, sku TEXT, change INTEGER, qty INTEGER)")

func qty(_ sku: String) -> Int {
    guard let r = query("SELECT qty FROM items WHERE sku = ?", [sku]).first else { fail("unknown item \(sku)") }
    return Int(r[0])!
}

func change(_ sku: String, _ n: Int) -> Int {
    let new = qty(sku) + n
    if new < 0 { fail("not enough \(sku) in stock") }
    query("UPDATE items SET qty = \(new) WHERE sku = ?", [sku])
    query("INSERT INTO history (sku, change, qty) VALUES (?, \(n), \(new))", [sku])
    return new
}

func number(_ s: String) -> Int {
    guard let n = Int(s), n > 0 else { fail("bad quantity \(s)") }
    return n
}

func show(_ rows: [[String]]) { for r in rows { print(r.joined(separator: "\t")) } }

let a = Array(args.dropFirst(4))
switch args[3] {
case "add":
    query("INSERT INTO items (sku, name, qty) VALUES (?, ?, 0)", a)
case "receive":
    print(change(a[0], number(a[1])))
case "ship":
    print(change(a[0], -number(a[1])))
case "order":
    guard let text = try? String(contentsOfFile: a[0], encoding: .utf8) else { fail("cannot read \(a[0])") }
    var items: [(String, Int)] = []
    for line in text.components(separatedBy: "\n") where !line.trimmingCharacters(in: .whitespaces).isEmpty {
        let parts = line.split(whereSeparator: { $0 == " " || $0 == "\t" }).map(String.init)
        if parts.count != 2 { fail("bad line: \(line)") }
        items.append((parts[0], number(parts[1])))
    }
    for (sku, n) in items where qty(sku) < n { fail("not enough \(sku)") }
    for (sku, n) in items { _ = change(sku, -n) }
    print("shipped \(items.count) lines")
case "show":
    _ = qty(a[0])
    show(query("SELECT sku, qty, name FROM items WHERE sku = ?", [a[0]]))
case "list":
    show(query("SELECT sku, qty, name FROM items ORDER BY sku"))
case "find":
    show(query("SELECT sku, qty, name FROM items WHERE name LIKE ? OR sku LIKE ? ORDER BY sku", ["%\(a[0])%", "%\(a[0])%"]))
case "history":
    _ = qty(a[0])
    for r in query("SELECT change, qty FROM history WHERE sku = ? ORDER BY id", [a[0]]) {
        print((r[0].hasPrefix("-") ? "" : "+") + r[0] + "\t" + r[1])
    }
default:
    fail("unknown command")
}
