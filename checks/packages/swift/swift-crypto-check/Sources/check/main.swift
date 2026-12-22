// Checks the guidance for swift-crypto 5.4.0.
// Run: checks/packages/run-swift.sh swift-crypto-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Crypto
import CryptoExtras
import CryptoKit
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "throws \(error)" } }

check("on macOS Crypto is CryptoKit: the types are the same", Crypto.SHA256.self == CryptoKit.SHA256.self, "\(String(reflecting: Crypto.SHA256.self))")

// Signatures
let key = P256.Signing.PrivateKey(), text = Data("message".utf8)
let ofDigestBytes = try key.signature(for: Data(SHA256.hash(data: text)))
let ofDigest = try key.signature(for: SHA256.hash(data: text))
check("signature(for: Data(digest)) hashes a second time: it isn't valid for the message", !key.publicKey.isValidSignature(ofDigestBytes, for: text), "valid: \(key.publicKey.isValidSignature(ofDigestBytes, for: text))")
check("signature(for: digest) is", key.publicKey.isValidSignature(ofDigest, for: text), "valid: \(key.publicKey.isValidSignature(ofDigest, for: text))")
check("rawRepresentation is 64 bytes; derRepresentation is ASN.1", ofDigest.rawRepresentation.count == 64 && ofDigest.derRepresentation.first == 0x30, "\(ofDigest.rawRepresentation.count) bytes, DER starts with \(ofDigest.derRepresentation.first!)")
let mixed = message { try P256.Signing.ECDSASignature(rawRepresentation: ofDigest.derRepresentation) }
check("reading one as the other throws", mixed.hasPrefix("throws"), mixed)

// Digests
let description = "\(SHA256.hash(data: text))"
check("a digest's description isn't the hex string", description.hasPrefix("SHA256 digest: "), description)
let hex = SHA256.hash(data: text).map { String(format: "%02x", $0) }.joined()
check("map each byte to get it", hex.count == 64 && description.hasSuffix(hex), hex)

// Passwords
let password = Data("password".utf8), salt = Data("0123456789abcdef".utf8)
let few = message { try KDF.Insecure.PBKDF2.deriveKey(from: password, salt: salt, using: .sha256, outputByteCount: 32, rounds: 100_000) }
check("PBKDF2 in CryptoExtras throws for fewer than 210000 rounds", few.hasPrefix("throws"), few)
let enough = try KDF.Insecure.PBKDF2.deriveKey(from: password, salt: salt, using: .sha256, outputByteCount: 32, rounds: 600_000)
let scrypt = try KDF.Scrypt.deriveKey(from: password, salt: salt, outputByteCount: 32, rounds: 131_072, blockSize: 8, parallelism: 1)
check("PBKDF2 with 600000 rounds and scrypt with N = 131072 work", enough.bitCount == 256 && scrypt.bitCount == 256, "\(enough.bitCount) and \(scrypt.bitCount) bits")

let old = message { try KDF.Insecure.PBKDF2.deriveKey(from: password, salt: salt, using: .sha256, outputByteCount: 32, unsafeUncheckedRounds: 1000).bitCount }
check("unsafeUncheckedRounds: accepts fewer", old == "no error: 256", old)

exit(failed ? 1 : 0)
