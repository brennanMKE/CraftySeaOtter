// Checks the guidance for ZIPFoundation 0.9.21.
// Run: checks/packages/run-swift.sh zipfoundation-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import ZIPFoundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func errorName(_ body: () throws -> Void) -> String {
    do { try body(); return "no error" } catch let error as CocoaError { return "CocoaError \(error.code.rawValue)" } catch { return "\(type(of: error)).\(error)" }
}

let files = FileManager.default
let work = files.temporaryDirectory.appendingPathComponent("check-zipfoundation-\(UUID().uuidString)")
try files.createDirectory(at: work, withIntermediateDirectories: true)
defer { try? files.removeItem(at: work) }
func exists(_ path: String) -> Bool { files.fileExists(atPath: work.appendingPathComponent(path).path) }

/// Writes a zip with these entries, in this order.
func zip(_ name: String, _ entries: [(String, Data)], _ method: CompressionMethod = .deflate) throws -> URL {
    let url = work.appendingPathComponent(name)
    let archive = try Archive(url: url, accessMode: .create)
    for (path, data) in entries {
        try archive.addEntry(with: path, type: .file, uncompressedSize: Int64(data.count), compressionMethod: method) { position, size in
            data.subdata(in: Int(position)..<Int(position) + size)
        }
    }
    return url
}

// Entry paths
let evil = try zip("evil.zip", [("good.txt", Data("good".utf8)), ("../escaped.txt", Data("evil".utf8)), ("last.txt", Data("last".utf8))])
let loop = work.appendingPathComponent("loop")
for entry in try Archive(url: evil, accessMode: .read) {
    _ = try Archive(url: evil, accessMode: .read).extract(entry, to: loop.appendingPathComponent(entry.path))
}
check("extract(_:to:) in a loop writes ../escaped.txt outside the folder", exists("escaped.txt"), "escaped.txt next to loop/: \(exists("escaped.txt"))")
try files.removeItem(at: work.appendingPathComponent("escaped.txt"))
let whole = work.appendingPathComponent("whole")
let refusal = errorName { try files.unzipItem(at: evil, to: whole) }
check("unzipItem refuses the same archive", refusal != "no error" && !exists("escaped.txt"), refusal)
check("but it stops in the middle: earlier entries stay on disk, later ones are missing", exists("whole/good.txt") && !exists("whole/last.txt"), "good.txt \(exists("whole/good.txt")), last.txt \(exists("whole/last.txt"))")

// Existing files
let plain = try zip("plain.zip", [("a.txt", Data("a".utf8))])
let again = work.appendingPathComponent("again")
try files.unzipItem(at: plain, to: again)
let second = errorName { try files.unzipItem(at: plain, to: again) }
check("unzipItem never overwrites: a second unzip to the same folder throws", second == "CocoaError 516", second)

// Checksums
var bytes = try Data(contentsOf: try zip("stored.zip", [("a.txt", Data("amount=100".utf8))], .none))
let range = bytes.range(of: Data("amount=100".utf8))!
bytes.replaceSubrange(range, with: Data("amount=900".utf8))
let damaged = work.appendingPathComponent("damaged.zip")
try bytes.write(to: damaged)
let archive = try Archive(url: damaged, accessMode: .read)
let entry = archive["a.txt"]!
var text = Data()
let crc = try archive.extract(entry) { text.append($0) }
check("extract returns changed data without an error", String(decoding: text, as: UTF8.self) == "amount=900", String(decoding: text, as: UTF8.self))
check("comparing its result with entry.checksum finds the change", crc != entry.checksum, "equal: \(crc == entry.checksum)")
let unzipDamaged = errorName { try files.unzipItem(at: damaged, to: work.appendingPathComponent("damaged")) }
check("unzipItem compares them itself", unzipDamaged.contains("invalidCRC32"), unzipDamaged)

// Size
let bomb = try zip("bomb.zip", [("zeros", Data(count: 50_000_000))])
let packed = try files.attributesOfItem(atPath: bomb.path)[.size] as! Int
try files.unzipItem(at: bomb, to: work.appendingPathComponent("bomb"))
let unpacked = try files.attributesOfItem(atPath: work.appendingPathComponent("bomb/zeros").path)[.size] as! Int
check("unzipItem has no size limit: under 100 KB became 50 MB", packed < 100_000 && unpacked == 50_000_000, "\(packed) bytes -> \(unpacked) bytes")
struct TooLarge: Error {}
var total = 0
let big = try Archive(url: bomb, accessMode: .read)
let limited = errorName {
    _ = try big.extract(big["zeros"]!) { chunk in
        total += chunk.count
        if total > 1_000_000 { throw TooLarge() }
    }
}
check("a consumer that counts bytes and throws stops it early", limited.contains("TooLarge") && total < 2_000_000, "\(limited) after \(total) bytes")

var forged = try Data(contentsOf: bomb)
var realSize = UInt32(50_000_000).littleEndian, claimedSize = UInt32(10).littleEndian
let real = Data(bytes: &realSize, count: 4), claimed = Data(bytes: &claimedSize, count: 4)
while let place = forged.range(of: real) { forged.replaceSubrange(place, with: claimed) }
let lying = work.appendingPathComponent("lying.zip")
try forged.write(to: lying)
let lyingArchive = try Archive(url: lying, accessMode: .read), lyingEntry = lyingArchive["zeros"]!
var delivered = 0
let lie = errorName { _ = try lyingArchive.extract(lyingEntry) { delivered += $0.count } }
check("entry.uncompressedSize is what the file claims: 10 bytes here, and more than that arrives", lyingEntry.uncompressedSize == 10 && delivered > 10, "claims \(lyingEntry.uncompressedSize), got \(delivered), \(lie)")

// Compression
let source = work.appendingPathComponent("log.txt")
try Data(repeating: 65, count: 1_000_000).write(to: source)
try files.zipItem(at: source, to: work.appendingPathComponent("default.zip"))
try files.zipItem(at: source, to: work.appendingPathComponent("deflate.zip"), compressionMethod: .deflate)
let sizes = try ["default.zip", "deflate.zip"].map { try files.attributesOfItem(atPath: work.appendingPathComponent($0).path)[.size] as! Int }
check("zipItem doesn't compress unless you pass .deflate", sizes[0] > 1_000_000 && sizes[1] < 10_000, sizes)

exit(failed ? 1 : 0)
