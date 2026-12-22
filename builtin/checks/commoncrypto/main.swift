// Checks the guidance for CommonCrypto.
// Run: swift builtin/checks/commoncrypto/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import CommonCrypto
import CryptoKit
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

func crypt(_ op: Int, _ data: [UInt8], key: [UInt8], iv: [UInt8]?) -> (status: Int32, out: [UInt8]) {
    var out = [UInt8](repeating: 0, count: data.count + kCCBlockSizeAES128)
    var n = 0
    let status = CCCrypt(CCOperation(op), CCAlgorithm(kCCAlgorithmAES), CCOptions(kCCOptionPKCS7Padding),
                         key, key.count, iv, data, data.count, &out, out.count, &n)
    return (status, Array(out.prefix(n)))
}
func pbkdf2(_ password: String, length: Int) -> [UInt8] {
    var key = [UInt8](repeating: 0, count: 32)
    let salt = [UInt8](repeating: 1, count: 16)
    let status = CCKeyDerivationPBKDF(CCPBKDFAlgorithm(kCCPBKDF2), password, length, salt, salt.count,
                                      CCPseudoRandomAlgorithm(kCCPRFHmacAlgSHA256), 1000, &key, key.count)
    precondition(status == 0)
    return key
}
let message = Array("transfer 100 to bob".utf8)
let key = [UInt8](repeating: 7, count: 32), iv = [UInt8](repeating: 3, count: 16)
let sealed = crypt(kCCEncrypt, message, key: key, iv: iv).out

// 1. No error for a wrong key or changed data.
check("the right key decrypts", crypt(kCCDecrypt, sealed, key: key, iv: iv).out == message, "same text")
var success = 0, wrongText = 0
for i in 0..<1000 {
    var wrong = key
    wrong[0] = UInt8(i & 255); wrong[1] = UInt8(i >> 8); wrong[2] = 9
    let r = crypt(kCCDecrypt, sealed, key: wrong, iv: iv)
    if r.status == kCCSuccess { success += 1 }
    if r.out != message { wrongText += 1 }
}
check("CCCrypt returns kCCSuccess for 1000 of 1000 wrong keys", success == 1000 && wrongText == 1000, "\(success) successes, \(wrongText) wrong texts")
var flipped = iv
flipped[9] ^= UInt8(ascii: "1") ^ UInt8(ascii: "9")
let forged = String(decoding: crypt(kCCDecrypt, sealed, key: key, iv: flipped).out, as: UTF8.self)
check("changing one IV byte changes the text without an error", forged == "transfer 900 to bob", forged)

let box = try AES.GCM.seal(message, using: SymmetricKey(data: key))
var refused = false
do { _ = try AES.GCM.open(box, using: SymmetricKey(size: .bits256)) } catch { refused = true }
check("AES.GCM in CryptoKit throws for a wrong key", refused, refused)

// 2. A nil IV is an all-zero IV.
let none = crypt(kCCEncrypt, message, key: key, iv: nil).out
check("a nil IV encrypts like an all-zero IV", none == crypt(kCCEncrypt, message, key: key, iv: [UInt8](repeating: 0, count: 16)).out, "same bytes")

// 3. Passphrase length and Unicode form.
let a = "\u{e9}\u{e9}pass-A", b = "\u{e9}\u{e9}pass-B"
check("with password.count as length, the end of a non-ASCII passphrase is ignored", pbkdf2(a, length: a.count) == pbkdf2(b, length: b.count), "same key")
check("with utf8.count, the keys differ", pbkdf2(a, length: a.utf8.count) != pbkdf2(b, length: b.utf8.count), "different keys")
let nfc = "caf\u{e9}", nfd = "cafe\u{301}"
check("equal Swift strings can give different keys", nfc == nfd && pbkdf2(nfc, length: nfc.utf8.count) != pbkdf2(nfd, length: nfd.utf8.count), "different keys")
let n1 = nfc.precomposedStringWithCanonicalMapping, n2 = nfd.precomposedStringWithCanonicalMapping
check("after precomposedStringWithCanonicalMapping the keys match", pbkdf2(n1, length: n1.utf8.count) == pbkdf2(n2, length: n2.utf8.count), "same key")

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
