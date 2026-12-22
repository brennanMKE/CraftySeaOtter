// Checks the guidance for GRDB 7.12.1.
// Run: checks/packages/run-swift.sh grdb-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import GRDB

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "throws \(error)" } }

let work = FileManager.default.temporaryDirectory.appendingPathComponent("check-grdb-\(UUID().uuidString)")
try FileManager.default.createDirectory(at: work, withIntermediateDirectories: true)
defer { try? FileManager.default.removeItem(at: work) }
func path(_ name: String) -> String { work.appendingPathComponent(name).path }

// SQL with values
let memory = try DatabaseQueue()
let input = "x'; DELETE FROM note; --"
let (viaSQL, viaLiteral, stored) = try memory.write { db in
    try db.execute(sql: "CREATE TABLE note(text TEXT); INSERT INTO note VALUES ('a'), ('b')")
    try db.execute(literal: "UPDATE note SET text = \(input) WHERE text = 'a'")
    let stored = try String.fetchAll(db, sql: "SELECT text FROM note")
    let viaLiteral = try Int.fetchOne(db, sql: "SELECT count(*) FROM note")!
    try db.execute(sql: "UPDATE note SET text = '\(input)' WHERE text = 'b'")
    return (try Int.fetchOne(db, sql: "SELECT count(*) FROM note")!, viaLiteral, stored)
}
check("interpolation in execute(sql:) runs the input as SQL: all rows are gone", viaSQL == 0, "\(viaSQL) rows")
check("the same text in execute(literal:) is bound as a value", viaLiteral == 2 && stored.contains(input), "\(viaLiteral) rows, stored \(stored)")

// Records
struct Plain: Codable, FetchableRecord, MutablePersistableRecord { static let databaseTableName = "item"; var id: Int64?; var name: String }
struct WithID: Codable, FetchableRecord, MutablePersistableRecord {
    static let databaseTableName = "item"
    var id: Int64?
    var name: String
    mutating func didInsert(_ inserted: InsertionSuccess) { id = inserted.rowID }
}
let (plainCount, plainID, withCount) = try memory.write { db in
    try db.create(table: "item") { $0.autoIncrementedPrimaryKey("id"); $0.column("name", .text).notNull() }
    var plain = Plain(id: nil, name: "a")
    try plain.save(db)
    plain.name = "b"
    try plain.save(db)
    let plainCount = try Plain.fetchCount(db)
    try Plain.deleteAll(db)
    var with = WithID(id: nil, name: "a")
    try with.save(db)
    with.name = "b"
    try with.save(db)
    return (plainCount, plain.id, try WithID.fetchCount(db))
}
check("a record without didInsert keeps id nil, so saving it twice makes two rows", plainCount == 2 && plainID == nil, "\(plainCount) rows, id \(plainID as Any)")
check("with didInsert setting the id, the second save updates", withCount == 1, "\(withCount) row")

// Schema
var migrator = DatabaseMigrator()
migrator.registerMigration("v1") { db in
    try db.create(table: "author") { $0.autoIncrementedPrimaryKey("id") }
    try db.create(table: "book") { t in
        t.autoIncrementedPrimaryKey("id")
        t.belongsTo("author", onDelete: .cascade).notNull()
    }
}
try migrator.migrate(memory)
let orphan = message { try memory.write { try $0.execute(sql: "INSERT INTO book(authorId) VALUES (99)") } }
check("foreign keys are enforced by default", orphan.contains("FOREIGN KEY"), orphan)

// Dates
let date = Date(timeIntervalSince1970: 1_800_000_000.123456)
let read = try memory.read { db in try Date.fetchOne(db, sql: "SELECT ?", arguments: [date])! }
check("a Date loses everything below a millisecond, so it isn't equal after reading", read != date && abs(read.timeIntervalSince(date)) < 0.001, "equal: \(read == date)")

// Full-text search
try memory.write { db in
    try db.create(virtualTable: "doc", using: FTS5()) { $0.column("body") }
    try db.execute(sql: "INSERT INTO doc VALUES ('swift c++ notes')")
}
let raw = message { try memory.read { db in try Int.fetchOne(db, sql: "SELECT count(*) FROM doc WHERE doc MATCH ?", arguments: ["c++"])! } }
check("what a user types isn't a valid FTS5 query: c++ throws, even as a bound argument", raw.hasPrefix("throws"), raw)
let safe = message { try memory.read { db in
    let pattern = FTS5Pattern(matchingAllTokensIn: "c++")
    return try Row.fetchAll(db, sql: "SELECT * FROM doc WHERE doc MATCH ?", arguments: [pattern]).count
} }
check("FTS5Pattern(matchingAllTokensIn:) finds the row", safe == "no error: 1", safe)

let nothing = FTS5Pattern(matchingAllTokensIn: " + ")
check("it is nil when the text has nothing to search for", nothing == nil, nothing as Any)

// Two connections to one file
let first = try DatabaseQueue(path: path("shared.sqlite"))
try first.write { try $0.execute(sql: "CREATE TABLE t(a)") }
func secondWrite(_ busyMode: Database.BusyMode?) throws -> String {
    var configuration = Configuration()
    if let busyMode { configuration.busyMode = busyMode }
    let second = try DatabaseQueue(path: path("shared.sqlite"), configuration: configuration)
    let locked = DispatchSemaphore(value: 0)
    DispatchQueue.global().async {
        try! first.write { db in
            try db.execute(sql: "INSERT INTO t VALUES (1)")
            locked.signal()
            usleep(300_000)
        }
    }
    locked.wait()
    return message { try second.write { try $0.execute(sql: "INSERT INTO t VALUES (2)") } }
}
let immediate = try secondWrite(nil)
check("a write while another process or connection writes fails at once", immediate.contains("SQLite error 5"), immediate)
let patient = try secondWrite(.timeout(5))
check("with busyMode = .timeout(5) it waits", patient.hasPrefix("no error"), patient)

var seen: [Int] = []
let lock = NSLock()
let observation = ValueObservation.tracking { try Int.fetchOne($0, sql: "SELECT count(*) FROM t")! }
let start = try first.read { try Int.fetchOne($0, sql: "SELECT count(*) FROM t")! }
let cancellable = observation.start(in: first, scheduling: .async(onQueue: DispatchQueue(label: "observe")), onError: { _ in }, onChange: { count in lock.withLock { seen.append(count - start) } })
usleep(300_000)
let other = try DatabaseQueue(path: path("shared.sqlite"))
try other.write { try $0.execute(sql: "INSERT INTO t VALUES (3)") }
usleep(300_000)
let afterOther = lock.withLock { seen }
try first.write { try $0.execute(sql: "INSERT INTO t VALUES (4)") }
usleep(300_000)
let afterOwn = lock.withLock { seen }
cancellable.cancel()
check("ValueObservation doesn't see writes made through another DatabaseQueue", afterOther == [0], afterOther)
check("it sees writes through its own", afterOwn == [0, 2], afterOwn)

// Copying a database in WAL mode
let pool = try DatabasePool(path: path("pool.sqlite"))
try pool.write { try $0.execute(sql: "CREATE TABLE t(a); INSERT INTO t VALUES (1)") }
try FileManager.default.copyItem(atPath: path("pool.sqlite"), toPath: path("copy.sqlite"))
let copied = message { try DatabaseQueue(path: path("copy.sqlite")).read { try Int.fetchOne($0, sql: "SELECT count(*) FROM t")! } }
check("copying only a DatabasePool's .sqlite file loses recent writes", copied != "no error: 1", copied)
let target = try DatabaseQueue(path: path("backup.sqlite"))
try pool.backup(to: target)
let backedUp = message { try target.read { try Int.fetchOne($0, sql: "SELECT count(*) FROM t")! } }
check("backup(to:) copies everything", backedUp == "no error: 1", backedUp)

exit(failed ? 1 : 0)
