// Checks the guidance for Security (keychain items).
// Run: swift builtin/checks/keychain/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
// It adds items with a throwaway service name to the login keychain and deletes
// them. It never shows a dialog and never reads other items.
import Foundation
import Security

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

SecKeychainSetUserInteractionAllowed(false)
let service = "otto-check-\(UUID().uuidString)"
func query(_ more: [CFString: Any]) -> CFDictionary {
    let base: [CFString: Any] = [kSecClass: kSecClassGenericPassword, kSecAttrService: service]
    return base.merging(more) { $1 } as CFDictionary
}
func add(_ account: String, _ more: [CFString: Any] = [:]) -> OSStatus {
    SecItemAdd(query([kSecAttrAccount: account, kSecValueData: Data("s".utf8)].merging(more) { $1 }), nil)
}
func count() -> Int {
    var out: CFTypeRef?
    let status = SecItemCopyMatching(query([kSecMatchLimit: kSecMatchLimitAll, kSecReturnAttributes: true]), &out)
    return status == errSecSuccess ? (out as! [Any]).count : 0
}

// 1. The data protection keychain needs an entitlement.
let protected = add("a", [kSecUseDataProtectionKeychain: true])
check("without an entitlement, kSecUseDataProtectionKeychain gives errSecMissingEntitlement (-34018)", protected == -34018, protected)

// 2. The file-based keychain ignores the accessibility class.
let accessible = add("a", [kSecAttrAccessible: kSecAttrAccessibleWhenUnlockedThisDeviceOnly])
check("without that key, adding with kSecAttrAccessible succeeds", accessible == errSecSuccess, accessible)
var item: CFTypeRef?
SecItemCopyMatching(query([kSecAttrAccount: "a", kSecReturnAttributes: true]), &item)
let attributes = item as? [String: Any] ?? [:]
check("the stored item has no accessibility class", !attributes.isEmpty && attributes[kSecAttrAccessible as String] == nil, attributes.keys.sorted())

// 3. Add does not replace; update does.
let again = add("a")
check("adding the same account again gives errSecDuplicateItem (-25299)", again == errSecDuplicateItem, again)
let update = SecItemUpdate(query([kSecAttrAccount: "a"]), [kSecValueData: Data("t".utf8)] as CFDictionary)
check("SecItemUpdate replaces the value", update == errSecSuccess, update)

// 4. Delete removes one match unless told otherwise.
_ = add("b"); _ = add("c")
let before = count()
SecItemDelete(query([:]))
let after = count()
check("SecItemDelete with three matches deletes one", before == 3 && after == 2, "\(before) then \(after)")

// 5. All matches with their data in one query.
var all: CFTypeRef?
let both = SecItemCopyMatching(query([kSecMatchLimit: kSecMatchLimitAll, kSecReturnData: true]), &all)
check("kSecMatchLimitAll with kSecReturnData gives errSecParam (-50)", both == errSecParam, both)

SecItemDelete(query([kSecMatchLimit: kSecMatchLimitAll]))
check("SecItemDelete with kSecMatchLimitAll deletes the rest", count() == 0, count())

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
