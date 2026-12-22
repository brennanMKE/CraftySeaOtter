// Checks the guidance for SQLite3.
// Run: swift builtin/checks/sqlite/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
// It works on a database in the temporary directory and removes it.
import Foundation
import SQLite3

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

let path = FileManager.default.temporaryDirectory.appending(path: "otto-check-\(UUID().uuidString).db").path
func open() -> OpaquePointer { var db: OpaquePointer?; sqlite3_open(path, &db); return db! }
@discardableResult func run(_ db: OpaquePointer, _ sql: String) -> Int32 { sqlite3_exec(db, sql, nil, nil, nil) }
func value(_ db: OpaquePointer, _ sql: String) -> String {
    var st: OpaquePointer?
    guard sqlite3_prepare_v2(db, sql, -1, &st, nil) == SQLITE_OK else { return "error" }
    defer { sqlite3_finalize(st) }
    guard sqlite3_step(st) == SQLITE_ROW else { return "no row" }
    return sqlite3_column_text(st, 0).map { String(cString: $0) } ?? "NULL"
}
let a = open(), b = open()
run(a, "CREATE TABLE t(id INTEGER PRIMARY KEY, name TEXT); CREATE TABLE child(t INTEGER REFERENCES t(id));")

// 1. Binding a Swift string.
func bind(_ destructor: sqlite3_destructor_type?) -> String {
    run(a, "DELETE FROM t")
    var st: OpaquePointer?
    sqlite3_prepare_v2(a, "INSERT INTO t(name) VALUES (?)", -1, &st, nil)
    let name = "a name long enough to need the heap " + String(repeating: "x", count: 20)
    sqlite3_bind_text(st, 1, name, -1, destructor)
    for i in 0..<100 { _ = ("other text that reuses the memory \(i) " + String(repeating: "y", count: 20)).withCString(strlen) }
    sqlite3_step(st); sqlite3_finalize(st)
    return value(a, "SELECT name FROM t") == name ? "same text" : "other text"
}
let transient = unsafeBitCast(-1, to: sqlite3_destructor_type.self)
check("sqlite3_bind_text with a nil destructor stores freed memory", bind(nil) == "other text", "other text")
check("with SQLITE_TRANSIENT it stores the string", bind(transient) == "same text", "same text")

// 2. Threads.
check("the system library is built with THREADSAFE=2", sqlite3_threadsafe() == 2, sqlite3_threadsafe())
check("a connection from sqlite3_open has no mutex", sqlite3_db_mutex(a) == nil, "none")
var full: OpaquePointer?
sqlite3_open_v2(path, &full, SQLITE_OPEN_READWRITE | SQLITE_OPEN_FULLMUTEX, nil)
check("with SQLITE_OPEN_FULLMUTEX it has one", sqlite3_db_mutex(full) != nil, "mutex")
sqlite3_close(full)

// 3. Double quotes.
run(a, "DELETE FROM t; INSERT INTO t VALUES (1, 'ann')")
check("a misspelled column in double quotes is a string", value(a, "SELECT \"nmae\" FROM t") == "nmae", value(a, "SELECT \"nmae\" FROM t"))
check("so a filter on it matches nothing, without an error", value(a, "SELECT id FROM t WHERE \"nmae\" = 'ann'") == "no row", "no row")
check("in square brackets or bare it is an error", value(a, "SELECT [nmae] FROM t") == "error" && value(a, "SELECT nmae FROM t") == "error", "error")

// 4. Off by default.
check("foreign keys are not enforced", value(a, "PRAGMA foreign_keys") == "0" && run(a, "INSERT INTO child VALUES (99)") == SQLITE_OK, "orphan row stored")
run(a, "PRAGMA foreign_keys = ON")
check("after PRAGMA foreign_keys = ON they are", run(a, "INSERT INTO child VALUES (98)") != SQLITE_OK, "refused")
check("the busy timeout is 0", value(a, "PRAGMA busy_timeout") == "0", value(a, "PRAGMA busy_timeout"))

// 5. A read transaction that turns into a write.
run(a, "PRAGMA journal_mode = WAL")
sqlite3_busy_timeout(b, 1000)
run(b, "BEGIN"); _ = value(b, "SELECT count(*) FROM t")
run(a, "INSERT INTO t VALUES (2, 'bob')")
var status: Int32 = 0
let waited = ContinuousClock().measure { status = run(b, "INSERT INTO t VALUES (3, 'cy')") }
check("in WAL mode, BEGIN, read, then write fails with SQLITE_BUSY after another connection wrote", status == SQLITE_BUSY, "\(status), extended \(sqlite3_extended_errcode(b))")
check("the busy timeout does not help", waited < .milliseconds(500), "failed at once")
run(b, "ROLLBACK")
let immediate = run(b, "BEGIN IMMEDIATE")
_ = value(b, "SELECT count(*) FROM t")
let write = run(b, "INSERT INTO t VALUES (3, 'cy')"), commit = run(b, "COMMIT")
check("with BEGIN IMMEDIATE it works", immediate == 0 && write == 0 && commit == 0, "\(immediate), \(write), \(commit)")

sqlite3_close(a); sqlite3_close(b)
for suffix in ["", "-wal", "-shm"] { try? FileManager.default.removeItem(atPath: path + suffix) }

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
