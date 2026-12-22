import Foundation
import SQLite3

struct Failure: Error, CustomStringConvertible {
    let description: String
    init(_ text: String) { description = text }
}

/// A thin layer over the SQLite C API: every value is bound, every result checked.
final class Database {
    private var handle: OpaquePointer?
    private static let copyText = unsafeBitCast(-1, to: sqlite3_destructor_type.self) // SQLITE_TRANSIENT

    init(path: String) throws {
        guard sqlite3_open(path, &handle) == SQLITE_OK else { throw failure() }
        sqlite3_busy_timeout(handle, 30_000)
    }

    deinit { sqlite3_close(handle) }

    private func failure() -> Failure { Failure(String(cString: sqlite3_errmsg(handle))) }

    @discardableResult
    func run(_ sql: String, _ args: [Any] = []) throws -> [[Any]] {
        var statement: OpaquePointer?
        guard sqlite3_prepare_v2(handle, sql, -1, &statement, nil) == SQLITE_OK else { throw failure() }
        defer { sqlite3_finalize(statement) }
        for (i, arg) in args.enumerated() {
            let code: Int32
            if let n = arg as? Int64 {
                code = sqlite3_bind_int64(statement, Int32(i + 1), n)
            } else {
                code = sqlite3_bind_text(statement, Int32(i + 1), arg as! String, -1, Self.copyText)
            }
            guard code == SQLITE_OK else { throw failure() }
        }
        var rows: [[Any]] = []
        while true {
            switch sqlite3_step(statement) {
            case SQLITE_DONE: return rows
            case SQLITE_ROW:
                rows.append((0..<sqlite3_column_count(statement)).map { c in
                    sqlite3_column_type(statement, c) == SQLITE_INTEGER
                        ? sqlite3_column_int64(statement, c) as Any
                        : String(cString: sqlite3_column_text(statement, c)) as Any
                })
            default: throw failure()
            }
        }
    }

    /// Runs the work in one transaction that holds the write lock from its start.
    func transaction<T>(_ work: () throws -> T) throws -> T {
        try run("BEGIN IMMEDIATE")
        do {
            let result = try work()
            try run("COMMIT")
            return result
        } catch {
            _ = try? run("ROLLBACK")
            throw error
        }
    }
}

struct Stockroom {
    let db: Database

    init(path: String) throws {
        db = try Database(path: path)
        try db.transaction {
            try db.run("CREATE TABLE IF NOT EXISTS items (sku TEXT PRIMARY KEY, name TEXT NOT NULL, quantity INTEGER NOT NULL DEFAULT 0 CHECK (quantity >= 0))")
            try db.run("CREATE TABLE IF NOT EXISTS changes (id INTEGER PRIMARY KEY AUTOINCREMENT, sku TEXT NOT NULL REFERENCES items(sku), change INTEGER NOT NULL, quantity INTEGER NOT NULL)")
        }
    }

    func quantity(_ sku: String) throws -> Int64 {
        guard let row = try db.run("SELECT quantity FROM items WHERE sku = ?", [sku]).first else {
            throw Failure("there is no item \(sku)")
        }
        return row[0] as! Int64
    }

    /// Call inside a transaction.
    func change(_ sku: String, by delta: Int64) throws -> Int64 {
        let old = try quantity(sku)
        let (new, overflow) = old.addingReportingOverflow(delta)
        if overflow { throw Failure("the quantity of \(sku) would be too large") }
        if new < 0 { throw Failure("only \(old) of \(sku) in stock") }
        try db.run("UPDATE items SET quantity = ? WHERE sku = ?", [new, sku])
        try db.run("INSERT INTO changes (sku, change, quantity) VALUES (?, ?, ?)", [sku, delta, new])
        return new
    }

    func items(where match: (String, String) -> Bool = { _, _ in true }) throws -> [String] {
        try db.run("SELECT sku, quantity, name FROM items ORDER BY sku")
            .filter { match($0[0] as! String, $0[2] as! String) }
            .map(line)
    }

    func line(_ row: [Any]) -> String { "\(row[0])\t\(row[1])\t\(row[2])" }
}

func quantity(_ text: some StringProtocol) throws -> Int64 {
    guard !text.isEmpty, text.utf8.allSatisfy({ (48...57).contains($0) }), let n = Int64(text), n > 0 else {
        throw Failure("\"\(text)\" is not a quantity; it must be a whole number, 1 or more")
    }
    return n
}

func readOrder(_ path: String) throws -> [(String, Int64)] {
    let text = try String(contentsOfFile: path, encoding: .utf8)
    return try text.split(whereSeparator: \.isNewline).enumerated().compactMap { i, line in
        let words = line.split(whereSeparator: \.isWhitespace)
        if words.isEmpty { return nil }
        guard words.count == 2 else { throw Failure("can't read the order line \"\(line)\"") }
        return (String(words[0]), try quantity(words[1]))
    }
}

func main() throws {
    let usage = Failure("usage: stockroom --db FILE add SKU NAME | receive SKU QTY | ship SKU QTY | order FILE | show SKU | list | find TEXT | history SKU")
    let args = Array(CommandLine.arguments.dropFirst())
    guard args.count >= 3, args[0] == "--db" else { throw usage }
    let command = args[2], rest = Array(args.dropFirst(3))
    let open = { try Stockroom(path: args[1]) }

    switch (command, rest.count) {
    case ("add", 2):
        guard !rest[0].isEmpty, !rest[0].contains(where: \.isWhitespace) else { throw Failure("an SKU can't be empty or contain spaces") }
        let room = try open()
        try room.db.transaction {
            guard try room.db.run("SELECT 1 FROM items WHERE sku = ?", [rest[0]]).isEmpty else {
                throw Failure("there is already an item \(rest[0])")
            }
            try room.db.run("INSERT INTO items (sku, name) VALUES (?, ?)", [rest[0], rest[1]])
        }
    case ("receive", 2), ("ship", 2):
        let n = try quantity(rest[1]), room = try open()
        print(try room.db.transaction { try room.change(rest[0], by: command == "ship" ? -n : n) })
    case ("order", 1):
        let lines = try readOrder(rest[0]), room = try open()
        try room.db.transaction {
            for (sku, n) in lines { _ = try room.change(sku, by: -n) }
        }
        print("shipped \(lines.count) lines")
    case ("show", 1):
        let room = try open()
        guard let row = try room.db.run("SELECT sku, quantity, name FROM items WHERE sku = ?", [rest[0]]).first else {
            throw Failure("there is no item \(rest[0])")
        }
        print(room.line(row))
    case ("list", 0):
        try open().items().forEach { print($0) }
    case ("find", 1):
        // SQLite's LIKE only folds ASCII letters, so match here.
        let hit = { (s: String) in rest[0].isEmpty || s.range(of: rest[0], options: .caseInsensitive) != nil }
        try open().items { sku, name in hit(sku) || hit(name) }.forEach { print($0) }
    case ("history", 1):
        let room = try open()
        _ = try room.quantity(rest[0])
        for row in try room.db.run("SELECT change, quantity FROM changes WHERE sku = ? ORDER BY id", [rest[0]]) {
            let change = row[0] as! Int64
            print("\(change > 0 ? "+" : "")\(change)\t\(row[1])")
        }
    default:
        throw usage
    }
}

do {
    try main()
} catch let error as Failure {
    FileHandle.standardError.write(Data("stockroom: \(error)\n".utf8))
    exit(1)
} catch {
    FileHandle.standardError.write(Data("stockroom: \(error.localizedDescription)\n".utf8))
    exit(1)
}
