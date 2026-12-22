import Foundation

func warn(_ s: String) { FileHandle.standardError.write(Data((s + "\n").utf8)) }

var args = Array(CommandLine.arguments.dropFirst())
let dryRun = args.contains("--dry-run")
args.removeAll { $0 == "--dry-run" }
guard args.count == 2 else { warn("usage: sortshots [--dry-run] SOURCE DEST"); exit(1) }

let fm = FileManager.default
let source = URL(fileURLWithPath: args[0]).standardizedFileURL
let dest = URL(fileURLWithPath: args[1]).standardizedFileURL
guard fm.fileExists(atPath: source.path) else { warn("no such folder: \(source.path)"); exit(1) }

let formatter = DateFormatter()
formatter.dateFormat = "YYYY/MM"

var files: [URL] = []
let keys: [URLResourceKey] = [.isRegularFileKey, .contentModificationDateKey]
if let e = fm.enumerator(at: source, includingPropertiesForKeys: keys, options: [.skipsHiddenFiles]) {
    for case let url as URL in e where !url.path.hasPrefix(dest.path) {
        if (try? url.resourceValues(forKeys: [.isRegularFileKey]))?.isRegularFile == true { files.append(url) }
    }
}
files.sort { $0.path < $1.path }

var failed = false
for file in files {
    let rel = String(file.path.dropFirst(source.path.count + 1))
    do {
        let date = try file.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate!
        let folder = formatter.string(from: date)
        let dir = dest.appendingPathComponent(folder)
        if !dryRun { try fm.createDirectory(at: dir, withIntermediateDirectories: true) }
        let ext = file.pathExtension
        let base = file.deletingPathExtension().lastPathComponent
        var name = file.lastPathComponent
        var n = 0
        var duplicate = false
        while fm.fileExists(atPath: dir.appendingPathComponent(name).path) {
            if fm.contentsEqual(atPath: file.path, andPath: dir.appendingPathComponent(name).path) {
                duplicate = true
                break
            }
            n += 1
            name = "\(base)-\(n)" + (ext.isEmpty ? "" : ".\(ext)")
        }
        if duplicate {
            if !dryRun { try fm.removeItem(at: file) }
            print("duplicate \(rel) = \(folder)/\(name)")
        } else {
            if !dryRun { try fm.moveItem(at: file, to: dir.appendingPathComponent(name)) }
            print("moved \(rel) -> \(folder)/\(name)")
        }
    } catch {
        warn("\(rel): \(error.localizedDescription)")
        failed = true
    }
}
exit(failed ? 1 : 0)
