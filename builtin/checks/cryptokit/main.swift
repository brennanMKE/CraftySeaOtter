// Checks the avoid_when guidance for CryptoKit.
// Run: swift builtin/checks/cryptokit/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import CommonCrypto
import CryptoKit
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: String) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

// 1. The public interface has HKDF and no password-based key derivation.
let xcrun = Process()
let pipe = Pipe()
xcrun.executableURL = URL(filePath: "/usr/bin/xcrun")
xcrun.arguments = ["--sdk", "macosx", "--show-sdk-path"]
xcrun.standardOutput = pipe
try xcrun.run()
let sdk = String(decoding: pipe.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    .trimmingCharacters(in: .whitespacesAndNewlines)
let module = URL(filePath: sdk + "/System/Library/Frameworks/CryptoKit.framework/Modules/CryptoKit.swiftmodule")
let file = try FileManager.default.contentsOfDirectory(at: module, includingPropertiesForKeys: nil)
    .first { $0.lastPathComponent.hasSuffix("-apple-macos.swiftinterface") }!
let interface = try String(contentsOf: file, encoding: .utf8).lowercased()
let hits = ["pbkdf", "scrypt", "argon", "password", "passphrase"].filter(interface.contains)
check("CryptoKit has HKDF", interface.contains("struct hkdf"), "\(interface.contains("struct hkdf"))")
check("CryptoKit names no password-based key derivation", hits.isEmpty, "\(hits)")

// 2. HKDF has no work factor, so guessing a passphrase through it is cheap.
let salt = Data((0..<16).map { UInt8($0) })
let clock = ContinuousClock()
let hkdf = clock.measure {
    for i in 0..<1000 {
        _ = HKDF<SHA256>.deriveKey(inputKeyMaterial: SymmetricKey(data: Data("guess \(i)".utf8)),
                                   salt: salt, info: Data(), outputByteCount: 32)
    }
} / 1000

// 3. CommonCrypto's PBKDF2 has one: the rounds argument.
var key = [UInt8](repeating: 0, count: 32)
var status: Int32 = -1
let password = "correct horse"
let pbkdf2 = clock.measure {
    status = CCKeyDerivationPBKDF(CCPBKDFAlgorithm(kCCPBKDF2), password, password.utf8.count,
                                  [UInt8](salt), salt.count, CCPseudoRandomAlgorithm(kCCPRFHmacAlgSHA256),
                                  600_000, &key, key.count)
}
check("CCKeyDerivationPBKDF in CommonCrypto derives a key", status == 0 && key != [UInt8](repeating: 0, count: 32), "status \(status)")
check("one HKDF guess costs less than 1/1000 of one PBKDF2 guess at 600,000 rounds", hkdf * 1000 < pbkdf2, "\(hkdf * 1000 < pbkdf2)")

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
