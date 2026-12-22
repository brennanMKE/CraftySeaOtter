// Checks the guidance for Compression.
// Run: swift builtin/checks/compression/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Compression
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

func encode(_ d: [UInt8]) -> [UInt8] {
    var out = [UInt8](repeating: 0, count: d.count + 1000)
    let n = compression_encode_buffer(&out, out.count, d, d.count, nil, COMPRESSION_ZLIB)
    return Array(out.prefix(n))
}
func decode(_ d: [UInt8], capacity: Int) -> [UInt8] {
    var out = [UInt8](repeating: 0, count: capacity)
    let n = compression_decode_buffer(&out, capacity, d, d.count, nil, COMPRESSION_ZLIB)
    return Array(out.prefix(n))
}
func pipe(_ tool: String, _ args: [String], _ input: [UInt8]) throws -> (status: Int32, out: [UInt8]) {
    let p = Process(), i = Pipe(), o = Pipe()
    p.executableURL = URL(filePath: tool); p.arguments = args
    p.standardInput = i; p.standardOutput = o; p.standardError = FileHandle.nullDevice
    try p.run()
    try i.fileHandleForWriting.write(contentsOf: Data(input)); try i.fileHandleForWriting.close()
    let out = Array(o.fileHandleForReading.readDataToEndOfFile())
    p.waitUntilExit()
    return (p.terminationStatus, out)
}
let source = (0..<10_000).map { UInt8(truncatingIfNeeded: $0 * $0 % 251) }
let packed = encode(source)

// 1. A small output buffer truncates without an error.
let short = decode(packed, capacity: 5000)
check("compression_decode_buffer fills a small buffer and reports no error", short == Array(source.prefix(5000)), "\(short.count) of \(source.count) bytes")
var capacity = 1000, whole = decode(packed, capacity: capacity)
while whole.count == capacity { capacity *= 2; whole = decode(packed, capacity: capacity) }
check("growing the buffer while the result fills it gives everything", whole == source, "\(whole.count) bytes")
let foundation = try (Data(packed) as NSData).decompressed(using: .zlib) as Data
check("NSData.decompressed(using:) needs no size", Array(foundation) == source, "\(foundation.count) bytes")

// 2. COMPRESSION_ZLIB is raw deflate.
let text = Array("hello hello hello hello".utf8)
let gzip = try pipe("/usr/bin/gzip", ["-nc"], text).out
let viaGzip = decode(gzip, capacity: 1000)
check("it does not decode gzip data", viaGzip != text, "\(viaGzip.count) bytes")
check("gunzip refuses its output", try pipe("/usr/bin/gunzip", ["-c"], encode(text)).status != 0, "error status")
// "hello hello hello hello" as RFC 1950: header 78 9c, raw deflate, Adler-32.
let deflated = encode(text)
var s1: UInt32 = 1, s2: UInt32 = 0
for b in text { s1 = (s1 + UInt32(b)) % 65521; s2 = (s2 + s1) % 65521 }
let adler = (s2 << 16 | s1).bigEndian
let zlib = [0x78, 0x9c] + deflated + withUnsafeBytes(of: adler) { Array($0) }
let python = "import sys,zlib; sys.stdout.buffer.write(zlib.decompress(sys.stdin.buffer.read()))"
let decoded = try pipe("/usr/bin/xcrun", ["python3", "-c", python], zlib)
check("adding 78 9c and Adler-32 gives data that zlib reads", decoded.out == text, "\(decoded.out.count) bytes")
check("it does not decode data with a zlib header", decode(zlib, capacity: 1000) != text, "\(decode(zlib, capacity: 1000).count) bytes, no error")
check("without the first 2 and last 4 bytes it does", decode(Array(zlib.dropFirst(2).dropLast(4)), capacity: 1000) == text, "\(text.count) bytes")

// 3. No checksum. Change one bit in each byte in turn and count wrong results.
func silent(_ algorithm: NSData.CompressionAlgorithm) throws -> (wrong: Int, of: Int) {
    let good = try (Data(source) as NSData).compressed(using: algorithm) as Data
    var wrong = 0
    for i in good.indices {
        var bad = good
        bad[i] ^= 1
        if let out = try? (bad as NSData).decompressed(using: algorithm) as Data, Array(out) != source { wrong += 1 }
    }
    return (wrong, good.count)
}
for (name, algorithm) in [("zlib", NSData.CompressionAlgorithm.zlib), ("lz4", .lz4), ("lzfse", .lzfse)] {
    let r = try silent(algorithm)
    check("decompressed(using: .\(name)) often returns wrong data for a changed bit, without an error", r.wrong > r.of / 3, "\(r.wrong) of \(r.of) changes")
}
let lzma = try silent(.lzma)
check("with .lzma it never does", lzma.wrong == 0, "\(lzma.wrong) of \(lzma.of) changes")

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
