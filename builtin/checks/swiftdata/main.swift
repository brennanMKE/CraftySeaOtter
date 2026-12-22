// Checks the guidance for SwiftData.
// Run: swift builtin/checks/swiftdata/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
// Its stores are in memory or in a temporary directory that it removes.
import Foundation
import SwiftData

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

@Model final class Item {
    @Attribute(.unique) var key: String
    var count: Int
    init(key: String, count: Int) { self.key = key; self.count = count }
}
@Model final class List {
    var entries: [Entry] = []
    @Relationship(deleteRule: .cascade) var owned: [Owned] = []
    init() {}
}
@Model final class Entry { var position: Int; var list: List?; init(_ position: Int) { self.position = position } }
@Model final class Owned { var list: List?; init() {} }
enum Old { @Model final class Record { var name: String; init(name: String) { self.name = name } } }
enum Required { @Model final class Record { var name: String; var size: Int; init(name: String, size: Int = 7) { self.name = name; self.size = size } } }
enum Defaulted { @Model final class Record { var name: String; var size: Int = 7; init(name: String, size: Int) { self.name = name; self.size = size } } }

if let path = ProcessInfo.processInfo.environment["OTTO_CHECK_STORE"] {
    let c = try ModelContainer(for: Defaulted.Record.self, configurations: ModelConfiguration(url: URL(filePath: path)))
    print(try ModelContext(c).fetch(FetchDescriptor<Defaulted.Record>()).map(\.size))
    exit(0)
}

let container = try ModelContainer(for: Item.self, List.self, Entry.self, Owned.self, configurations: ModelConfiguration(isStoredInMemoryOnly: true))
let context = ModelContext(container)

// 1. A unique attribute replaces.
context.insert(Item(key: "a", count: 1)); try context.save()
context.insert(Item(key: "a", count: 0)); try context.save()
let items = try context.fetch(FetchDescriptor<Item>()).map(\.count)
check("inserting a second model with the same .unique value overwrites the first, without an error", items == [0], items)

// 2. To-many order.
let list = List()
context.insert(list)
for i in 0..<20 { list.entries.append(Entry(i)) }
try context.save()
let loaded = try ModelContext(container).fetch(FetchDescriptor<List>())[0].entries.map(\.position)
check("a to-many array does not keep its order", loaded.count == 20 && loaded != Array(0..<20), "20 entries in another order")
let sorted = try ModelContext(container).fetch(FetchDescriptor<Entry>(sortBy: [SortDescriptor(\.position)])).map(\.position)
check("a stored position gives the order back", sorted == Array(0..<20), "0 to 19")

// 3. Deleting a parent.
list.owned.append(Owned()); try context.save()
context.delete(list); try context.save()
let entries = try context.fetchCount(FetchDescriptor<Entry>()), owned = try context.fetchCount(FetchDescriptor<Owned>())
check("deleting the parent keeps its children by default", entries == 20, "\(entries) entries left")
check("with deleteRule: .cascade they are deleted", owned == 0, "\(owned) left")

// 4. A new property on an existing store. CoreData logs the failure to stderr.
let folder = FileManager.default.temporaryDirectory.appending(path: "otto-check-\(UUID().uuidString)")
try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
let configuration = ModelConfiguration(url: folder.appending(path: "store"))
do {
    let old = ModelContext(try ModelContainer(for: Old.Record.self, configurations: configuration))
    old.insert(Old.Record(name: "one")); try old.save()
}
// One process can't open both new versions: they share an entity name.
let copy = Process(), out = Pipe()
copy.executableURL = URL(filePath: "/usr/bin/env"); copy.arguments = ["swift", #filePath]
copy.environment = ProcessInfo.processInfo.environment.merging(["OTTO_CHECK_STORE": configuration.url.path]) { $1 }
copy.standardOutput = out; copy.standardError = FileHandle.nullDevice
var refused = false
do { _ = try ModelContainer(for: Required.Record.self, configurations: configuration) } catch { refused = true }
check("a new property with a default value only in init() makes ModelContainer throw on an old store", refused, "error")
try copy.run()
let sizes = String(decoding: out.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self).trimmingCharacters(in: .newlines)
copy.waitUntilExit()
check("one with a default value in its declaration opens the same store", sizes == "[7]", sizes)
try FileManager.default.removeItem(at: folder)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
