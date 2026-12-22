import Darwin
import Foundation

struct Failure: Error, CustomStringConvertible {
    let description: String
    init(_ text: String) { description = text }
}

func complain(_ text: String) {
    FileHandle.standardError.write(Data("sortshots: \(text)\n".utf8))
}

func errnoFailure(_ what: String) -> Failure { Failure("\(what): \(String(cString: strerror(errno)))") }

/// Resolves links and ".." also for paths whose last parts don't exist yet.
func canonical(_ path: String) -> String {
    if let p = realpath(path, nil) {
        defer { free(p) }
        return String(cString: p)
    }
    let url = URL(fileURLWithPath: path).standardizedFileURL
    let parent = url.deletingLastPathComponent().path
    if parent == url.path { return url.path }
    return (canonical(parent) as NSString).appendingPathComponent(url.lastPathComponent)
}

/// Regular, visible files below the folder, as paths relative to it.
func files(in root: String, except dest: String) throws -> [String] {
    var found: [String] = []
    func walk(_ relative: String) throws {
        let folder = relative.isEmpty ? root : root + "/" + relative
        guard let dir = opendir(folder) else { throw errnoFailure(folder) }
        defer { closedir(dir) }
        while let entry = readdir(dir) {
            let name = withUnsafePointer(to: &entry.pointee.d_name) {
                $0.withMemoryRebound(to: CChar.self, capacity: Int(MAXPATHLEN)) { String(cString: $0) }
            }
            if name.hasPrefix(".") { continue }
            let path = relative.isEmpty ? name : relative + "/" + name
            var info = stat()
            guard lstat(root + "/" + path, &info) == 0 else { throw errnoFailure(path) }
            switch info.st_mode & S_IFMT {
            case S_IFREG:
                found.append(path)
            case S_IFDIR where root + "/" + path != dest:
                do { try walk(path) } catch { complain("\(error)"); failed = true }
            default: break
            }
        }
    }
    if root != dest { try walk("") } // sorting a folder into itself: everything there counts as sorted
    return found.sorted()
}

func sameContents(_ a: String, _ b: String) throws -> Bool {
    var sa = stat(), sb = stat()
    guard stat(a, &sa) == 0 else { throw errnoFailure(a) }
    guard stat(b, &sb) == 0 else { throw errnoFailure(b) }
    guard sa.st_mode & S_IFMT == S_IFREG, sb.st_mode & S_IFMT == S_IFREG else { return false }
    if sa.st_size != sb.st_size { return false }
    let ha = try FileHandle(forReadingFrom: URL(fileURLWithPath: a))
    let hb = try FileHandle(forReadingFrom: URL(fileURLWithPath: b))
    defer { try? ha.close(); try? hb.close() }
    while true {
        let same: Bool? = try autoreleasepool {
            let da = try ha.read(upToCount: 1 << 20) ?? Data()
            let db = try hb.read(upToCount: 1 << 20) ?? Data()
            if da != db { return false }
            return da.isEmpty ? true : nil
        }
        if let same { return same }
    }
}

nonisolated(unsafe) var failed = false

func run() throws {
    var args = Array(CommandLine.arguments.dropFirst())
    let dry = args.contains("--dry-run")
    args.removeAll { $0 == "--dry-run" }
    guard args.count == 2 else { throw Failure("usage: sortshots [--dry-run] SOURCE DEST") }
    let source = canonical(args[0]), dest = canonical(args[1])
    var info = stat()
    guard stat(source, &info) == 0 else { throw errnoFailure(args[0]) }
    guard info.st_mode & S_IFMT == S_IFDIR else { throw Failure("\(args[0]) is not a folder") }

    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .current
    // For a dry run: names taken so far, folded as a case-insensitive disk would, and who took them.
    var planned: [String: String] = [:]

    func place(_ relative: String) throws -> String {
        let from = source + "/" + relative
        var info = stat()
        guard lstat(from, &info) == 0 else { throw errnoFailure(relative) }
        let date = Date(timeIntervalSince1970: TimeInterval(info.st_mtimespec.tv_sec))
        let day = calendar.dateComponents([.year, .month], from: date)
        let folder = String(format: "%04d/%02d", day.year!, day.month!)
        let name = (relative as NSString).lastPathComponent as NSString
        let ext = name.pathExtension.isEmpty ? "" : "." + name.pathExtension
        let stem = name.deletingPathExtension

        if !dry {
            try FileManager.default.createDirectory(atPath: dest + "/" + folder, withIntermediateDirectories: true)
        } else {
            for part in [dest, dest + "/" + folder.prefix(4), dest + "/" + folder] {
                var i = stat()
                if stat(part, &i) == 0, i.st_mode & S_IFMT != S_IFDIR { throw Failure("\(part) is not a folder") }
            }
        }
        var number = 0
        while true {
            let target = folder + "/" + (number == 0 ? name as String : "\(stem)-\(number)\(ext)")
            let to = dest + "/" + target
            let key = target.precomposedStringWithCanonicalMapping.lowercased()
            var i = stat()
            let taken: String? = planned[key] ?? (lstat(to, &i) == 0 ? to : nil)
            if let taken {
                if try sameContents(from, taken) {
                    if !dry, unlink(from) != 0 { throw errnoFailure(relative) }
                    return "duplicate \(relative) = \(target)"
                }
            } else if dry {
                planned[key] = from
                return "moved \(relative) -> \(target)"
            } else if try move(from, to) {
                return "moved \(relative) -> \(target)"
            } else {
                continue // somebody else took the name just now: look at it again
            }
            number += 1
        }
    }

    for relative in try files(in: source, except: dest) {
        do {
            print(try place(relative))
        } catch {
            complain("\(relative): \((error as? Failure)?.description ?? error.localizedDescription)")
            failed = true
        }
    }
}

/// Moves without ever replacing anything; false if the target name is taken.
func move(_ from: String, _ to: String) throws -> Bool {
    if renamex_np(from, to, UInt32(RENAME_EXCL)) == 0 { return true }
    if errno == EEXIST { return false }
    guard errno == EXDEV || errno == ENOTSUP else { throw errnoFailure(from) }
    // Another disk: copy to a temporary name, check, put in place, then delete.
    let temporary = to + ".sortshots-\(getpid())"
    defer { unlink(temporary) }
    guard copyfile(from, temporary, nil, copyfile_flags_t(COPYFILE_ALL | COPYFILE_EXCL)) == 0 else { throw errnoFailure(from) }
    guard try sameContents(from, temporary) else { throw Failure("the copy differs from the original") }
    if link(temporary, to) != 0 {
        if errno == EEXIST { return false }
        guard renamex_np(temporary, to, UInt32(RENAME_EXCL)) == 0 else { throw errnoFailure(to) }
    }
    guard unlink(from) == 0 else { throw errnoFailure(from) }
    return true
}

do {
    try run()
} catch {
    complain((error as? Failure)?.description ?? error.localizedDescription)
    failed = true
}
exit(failed ? 1 : 0)
