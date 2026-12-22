// Checks the guidance for FileManager and writing files.
// Run: swift builtin/checks/files/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
// It works in a new temporary directory and removes it.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

let fm = FileManager.default
let root = fm.temporaryDirectory.appending(path: "otto-check-\(UUID().uuidString)", directoryHint: .isDirectory)
try fm.createDirectory(at: root, withIntermediateDirectories: true)
func at(_ path: String) -> URL { root.appending(path: path) }
func text(_ path: String) -> String { (try? String(contentsOf: at(path), encoding: .utf8)) ?? "missing" }
func isLink(_ path: String) -> Bool { (try? fm.destinationOfSymbolicLink(atPath: at(path).path)) != nil }

// 1. An atomic write replaces a symbolic link.
try Data("old".utf8).write(to: at("target"))
try fm.createSymbolicLink(at: at("link"), withDestinationURL: at("target"))
try Data("new".utf8).write(to: at("link"), options: .atomic)
check("an atomic write to a link replaces the link and leaves its target", !isLink("link") && text("target") == "old", "target is \(text("target"))")
try fm.removeItem(at: at("link"))
try fm.createSymbolicLink(at: at("link"), withDestinationURL: at("target"))
try Data("new".utf8).write(to: at("link").resolvingSymlinksInPath(), options: .atomic)
check("resolving the link first updates the target", isLink("link") && text("target") == "new", "target is \(text("target"))")

// 2. Moving over a file.
try Data("next".utf8).write(to: at("next"))
var code = 0
do { try fm.moveItem(at: at("next"), to: at("target")) } catch { code = (error as NSError).code }
check("moveItem to an existing file throws fileWriteFileExists", code == CocoaError.fileWriteFileExists.rawValue, code)
code = 0
do { try fm.copyItem(at: at("next"), to: at("target")) } catch { code = (error as NSError).code }
check("so does copyItem", code == CocoaError.fileWriteFileExists.rawValue, code)
_ = try fm.replaceItemAt(at("target"), withItemAt: at("next"))
check("replaceItemAt replaces it", text("target") == "next", text("target"))

// 3. Enumerating hides errors.
try fm.createDirectory(at: at("tree/locked/inner"), withIntermediateDirectories: true)
try Data().write(to: at("tree/locked/inner/file"))
try fm.setAttributes([.posixPermissions: 0], ofItemAtPath: at("tree/locked").path)
let seen = fm.enumerator(at: at("tree"), includingPropertiesForKeys: nil)!.allObjects.count
var errors = 0
_ = fm.enumerator(at: at("tree"), includingPropertiesForKeys: nil) { _, _ in errors += 1; return true }!.allObjects
try fm.setAttributes([.posixPermissions: 0o700], ofItemAtPath: at("tree/locked").path)
check("without an errorHandler an unreadable directory is skipped", seen == 1, "\(seen) of 3 items")
check("the errorHandler reports it", errors == 1, "\(errors) error")
let missing = fm.enumerator(at: at("nowhere"), includingPropertiesForKeys: nil)
check("a missing directory gives an empty enumerator, not nil", missing != nil && missing!.allObjects.isEmpty, "empty")

// 4. A link to a directory.
try fm.createSymbolicLink(at: at("treelink"), withDestinationURL: at("tree"))
let through = fm.enumerator(at: at("treelink"), includingPropertiesForKeys: nil)!.allObjects.count
let resolved = fm.enumerator(at: at("treelink").resolvingSymlinksInPath(), includingPropertiesForKeys: nil)!.allObjects.count
check("enumerator(at:) on a link to a directory finds nothing", through == 0, through)
check("after resolvingSymlinksInPath it finds the items", resolved == 3, resolved)

// 5. Keeping a path inside a directory.
try fm.createDirectory(at: at("base"), withIntermediateDirectories: true)
try fm.createDirectory(at: at("outside"), withIntermediateDirectories: true)
try fm.createSymbolicLink(at: at("base/escape"), withDestinationURL: at("outside"))
let base = at("base").resolvingSymlinksInPath().path + "/"
let new = at("base/escape/new.txt")
check("standardizedFileURL accepts a path that leaves through a link", new.standardizedFileURL.path.hasPrefix(at("base").standardizedFileURL.path + "/"), "accepted")
check("so does resolvingSymlinksInPath while the file does not exist", new.resolvingSymlinksInPath().path.hasPrefix(base), "accepted")
let parent = new.deletingLastPathComponent().resolvingSymlinksInPath().path + "/"
check("resolving the existing parent directory shows it is outside", !parent.hasPrefix(base), "refused")

try fm.removeItem(at: root)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
