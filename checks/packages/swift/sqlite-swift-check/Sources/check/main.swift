// Checks the guidance for SQLite.swift 0.18.0.
// Run: checks/packages/run-swift.sh sqlite-swift-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import SQLite

let numbers = Table("numbers"), number = SQLite.Expression<Int64>("number"), note = SQLite.Expression<String>("note")
func makeNumbers() throws -> Connection {
    let db = try Connection(.inMemory)
    try db.execute("CREATE TABLE numbers(number INTEGER, note TEXT); INSERT INTO numbers VALUES (1, 'a'), (-9223372036854775808, NULL)")
    return db
}
// abs() of the second row is an error in SQLite. These modes crash or not in a process of their own.
switch CommandLine.arguments.dropFirst().first {
case "for-in":
    for row in try makeNumbers().prepare(numbers.select(number.absoluteValue)) { _ = row }
    exit(0)
case "iterator":
    do {
        let rows = try makeNumbers().prepareRowIterator(numbers.select(number.absoluteValue))
        while let row = try rows.failableNext() { _ = row }
    } catch { exit(3) }
    exit(0)
case "subscript":
    for row in try makeNumbers().prepare(numbers) { _ = row[note] }
    exit(0)
default: break
}

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "throws \(error)" } }
func run(_ mode: String) throws -> String {
    let process = Process()
    process.executableURL = Bundle.main.executableURL
    process.arguments = [mode]
    process.standardError = FileHandle.nullDevice
    try process.run()
    process.waitUntilExit()
    return process.terminationReason == .uncaughtSignal ? "crashed" : "exit status \(process.terminationStatus)"
}

// Errors while reading rows
let loop = try run("for-in")
check("an error while reading rows with for row in try db.prepare(query) crashes", loop == "crashed", loop)
let iterator = try run("iterator")
check("prepareRowIterator with failableNext() throws it", iterator == "exit status 3", iterator)
let null = try run("subscript")
check("row[column] crashes for NULL in a column declared as non-optional", null == "crashed", null)
let got = message { try makeNumbers().prepareRowIterator(numbers.filter(number < 0)).failableNext()!.get(note) }
check("row.get(column) throws instead", got.hasPrefix("throws"), got)

let optional = SQLite.Expression<String?>("note")
let values = try makeNumbers().prepareRowIterator(numbers.order(number)).map { try $0.get(optional) }
check("a column declared as String? reads NULL as nil", values == [nil, "a"], values)

// Foreign keys
let db = try Connection(.inMemory)
let schema = "CREATE TABLE author(id INTEGER PRIMARY KEY); CREATE TABLE book(author INTEGER REFERENCES author(id))"
try db.execute(schema)
let orphan = message { try db.run("INSERT INTO book VALUES (99)"); return db.foreignKeys }
check("foreign keys aren't enforced: a book of a missing author is stored", orphan == "no error: false", orphan)
db.foreignKeys = true
let refused = message { try db.run("INSERT INTO book VALUES (98)") }
check("after db.foreignKeys = true the insert throws", refused.contains("FOREIGN KEY"), refused)

// Busy
let file = FileManager.default.temporaryDirectory.appendingPathComponent("check-sqlite-swift-\(UUID().uuidString).db").path
defer { try? FileManager.default.removeItem(atPath: file) }
let one = try Connection(file), two = try Connection(file)
try one.execute("CREATE TABLE t(a); BEGIN IMMEDIATE")
let busy = message { try two.run("INSERT INTO t VALUES (1)") }
check("busyTimeout is 0: a second connection's write fails at once", busy.contains("locked") && two.busyTimeout == 0, busy)
two.busyTimeout = 5
DispatchQueue.global().asyncAfter(deadline: .now() + 0.3) { try! one.execute("COMMIT") }
let waited = message { try two.run("INSERT INTO t VALUES (1)"); return "stored" }
check("with busyTimeout = 5 it waits", waited == "no error: stored", waited)

// Values in SQL text
let names = try Connection(.inMemory)
try names.execute("CREATE TABLE person(name TEXT); INSERT INTO person VALUES ('a'), ('b')")
let input = "x' OR '1'='1"
let all = try names.scalar("SELECT count(*) FROM person WHERE name = '\(input)'") as! Int64
let bound = try names.scalar("SELECT count(*) FROM person WHERE name = ?", input) as! Int64
check("interpolation in SQL text runs the input as SQL; ? with an argument doesn't", all == 2 && bound == 0, "\(all) and \(bound) rows")

exit(failed ? 1 : 0)
