// Checks the guidance for CryptoSwift 1.10.0.
// Run: checks/packages/run-swift.sh cryptoswift-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import CryptoSwift
import CryptoKit
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "throws \(error)" } }

// AES with strings
let secret = Array("pay 100 to alice".utf8) + Array(" thanks".utf8)
let iv = "abcdefghijklmnop"
let aes = try AES(key: "0123456789abcdef0123456789abcdef", iv: iv)
let sealed = try aes.encrypt(secret)
var changedIV = Array(iv.utf8)
changedIV[4] ^= UInt8(ascii: "1") ^ UInt8(ascii: "9")
let forged = message { String(decoding: try AES(key: Array("0123456789abcdef0123456789abcdef".utf8), blockMode: CBC(iv: changedIV)).decrypt(sealed), as: UTF8.self) }
check("AES(key:iv:) is CBC without a tag: changed data decrypts to another message without an error", forged == "no error: pay 900 to alice thanks", forged)
let key16 = Data((0..<16).map { UInt8($0) }).base64EncodedString()
let asText = message { try AES(key: key16, iv: iv).keySize }
check("a Base64 key isn't decoded: 16 bytes in Base64 are taken as a 24-byte key, without an error", asText == "no error: 24", asText)
let same = try aes.encrypt(secret) == sealed
check("nothing adds a random IV: equal text gives equal output", same, "equal: \(same)")

// GCM
let key = Array<UInt8>(repeating: 7, count: 32), nonce = Array<UInt8>(repeating: 9, count: 12)
let detached = GCM(iv: nonce)
let out = try AES(key: key, blockMode: detached, padding: .noPadding).encrypt(secret)
check("GCM's default mode is .detached: the output has no tag, it is only in authenticationTag", out.count == secret.count && detached.authenticationTag?.count == 16, "\(out.count) bytes for \(secret.count), tag \(detached.authenticationTag?.count ?? 0)")
let lost = message { try AES(key: key, blockMode: GCM(iv: nonce), padding: .noPadding).decrypt(out) }
check("so the data can't be decrypted if the tag wasn't stored", lost.hasPrefix("throws"), lost)
let combined = try AES(key: key, blockMode: GCM(iv: nonce, mode: .combined), padding: .noPadding).encrypt(secret)
let opened = message { String(decoding: try CryptoKit.AES.GCM.open(.init(nonce: .init(data: nonce), ciphertext: combined.dropLast(16), tag: combined.suffix(16)), using: SymmetricKey(data: key)), as: UTF8.self) }
check("CryptoKit's AES.GCM reads what mode: .combined writes (ciphertext, then tag)", opened == "no error: pay 100 to alice thanks", opened)

// Defaults
let data = Array("data".utf8)
let mac = try CryptoSwift.HMAC(key: "key").authenticate(data), md5 = try CryptoSwift.HMAC(key: "key", variant: .md5).authenticate(data)
check("HMAC(key:) uses MD5 unless you pass a variant", mac == md5, "\(mac.count) bytes")
let salt = Array("0123456789abcdef".utf8), password = Array("password".utf8)
let standard = try PKCS5.PBKDF2(password: password, salt: salt).calculate(), rounds = try PKCS5.PBKDF2(password: password, salt: salt, iterations: 4096).calculate()
check("PBKDF2 does 4096 iterations unless you say otherwise", standard == rounds, "equal: \(standard == rounds)")

// Speed
func seconds(_ body: () throws -> Void) rethrows -> Double { let clock = ContinuousClock(); let time = try clock.measure(body); return Double(time.components.seconds) + Double(time.components.attoseconds) / 1e18 }
let block = Array<UInt8>(repeating: 1, count: 1_000_000)
let slow = seconds { _ = block.sha256() }, fast = seconds { _ = CryptoKit.SHA256.hash(data: block) }
check("SHA-256 of 1 MB in a debug build takes more than 20 times as long as CryptoKit", slow > 20 * fast, "more than 20 times: \(slow > 20 * fast)")
FileHandle.standardError.write(Data("sha256 \(slow) s, CryptoKit \(fast) s\n".utf8))

exit(failed ? 1 : 0)
