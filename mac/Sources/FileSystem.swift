import Foundation
import CoreServices

enum FS {
    static func expand(_ p: String) -> String {
        guard !p.isEmpty else { return p }
        return ((p as NSString).expandingTildeInPath as NSString).standardizingPath
    }

    static func stat(_ raw: String) -> [String: Any] {
        let p = expand(raw)
        var isDir: ObjCBool = false
        guard !p.isEmpty, FileManager.default.fileExists(atPath: p, isDirectory: &isDir) else { return ["exists": false] }
        return ["exists": true, "dir": isDir.boolValue, "path": p]
    }

    static func list(_ raw: String, showHidden: Bool) -> [[String: Any]] {
        let dir = URL(fileURLWithPath: expand(raw), isDirectory: true)
        let keys: [URLResourceKey] = [.isDirectoryKey, .contentModificationDateKey, .isHiddenKey, .isPackageKey]
        let opts: FileManager.DirectoryEnumerationOptions = showHidden ? [] : [.skipsHiddenFiles]
        guard let items = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: keys, options: opts) else { return [] }
        var out: [[String: Any]] = []
        out.reserveCapacity(items.count)
        for u in items {
            let v = try? u.resourceValues(forKeys: Set(keys))
            let isDir = (v?.isDirectory ?? false) && !(v?.isPackage ?? false)
            out.append([
                "name": u.lastPathComponent,
                "path": u.path,
                "dir": isDir,
                "mtime": (v?.contentModificationDate?.timeIntervalSince1970 ?? 0) * 1000,
            ])
        }
        return out
    }

    /// mode "meta": size and date only (HTML documents are streamed to the web view, see SchemeHandler).
    /// mode "source": for the source view; in big files over-long lines (embedded data) are shortened.
    /// Otherwise the whole text, or the beginning of it when the file is very big.
    static func read(_ path: String, mode: String) -> [String: Any] {
        let url = URL(fileURLWithPath: path)
        guard let attrs = try? FileManager.default.attributesOfItem(atPath: path) else { return ["error": "无法读取：\(url.lastPathComponent)"] }
        let size = (attrs[.size] as? NSNumber)?.intValue ?? 0
        let mtime = ((attrs[.modificationDate] as? Date)?.timeIntervalSince1970 ?? 0) * 1000
        guard let fh = try? FileHandle(forReadingFrom: url) else { return ["error": "没有权限读取：\(url.lastPathComponent)"] }
        defer { try? fh.close() }
        var out: [String: Any] = ["size": size, "mtime": mtime]
        if mode == "meta" { return out }
        let source = mode == "source"
        if size > (source ? 10 : 50) << 20 {
            let big = excerpt(fh, limit: (source ? 5 : 20) << 20, clipLines: source)
            out["text"] = big.text; out["clipped"] = big.clipped; out["truncated"] = big.truncated
            return out
        }
        guard let data = try? fh.readToEnd() ?? Data() else { return ["error": "无法读取：\(url.lastPathComponent)"] }
        out["text"] = decode(data)
        return out
    }

    /// Reads a big file piece by piece and returns at most about `limit` bytes of it, cut at a line end.
    /// With `clipLines`, lines over 10 000 bytes keep their first 2 000. Same behaviour as fsExcerpt in windows/fs.go.
    private static func excerpt(_ fh: FileHandle, limit: Int, clipLines: Bool) -> (text: String, clipped: Int, truncated: Bool) {
        let maxLine = clipLines ? 10_000 : limit
        var out = Data(), line = Data(), lineLen = 0, clipped = 0, truncated = false, first = true
        func endLine() {
            if lineLen > maxLine {
                if clipLines {
                    let n = cutPoint(line, 2_000)
                    out.append(line.prefix(n))
                    out.append(Data("\u{1}\(lineLen - n)\u{1}".utf8))
                    clipped += 1
                } else { out.append(line.prefix(cutPoint(line, line.count - 4))); truncated = true }
            } else { out.append(line) }
            line.removeAll(keepingCapacity: true); lineLen = 0
        }
        reading: while let chunk = try? fh.read(upToCount: 1 << 20), !chunk.isEmpty {
            if first {
                first = false
                if chunk.starts(with: [0xFF, 0xFE]) || chunk.starts(with: [0xFE, 0xFF]) { // UTF-16: no line handling
                    let rest = (try? fh.read(upToCount: limit)) ?? Data()
                    let all = chunk + rest
                    return (decode(all.prefix(all.count & ~1)), 0, true)
                }
            }
            var pos = chunk.startIndex
            while pos < chunk.endIndex {
                let nl = chunk[pos...].firstIndex(of: 10)
                let end = nl ?? chunk.endIndex
                if line.count < maxLine { line.append(chunk[pos..<min(end, pos + maxLine - line.count)]) }
                lineLen += end - pos
                guard let n = nl else { break }
                endLine(); out.append(10)
                pos = n + 1
                if out.count >= limit { truncated = true; break reading }
            }
            if !clipLines, out.count + lineLen > limit { // the next line would not fit
                if !out.isEmpty { line.removeAll(); lineLen = 0; truncated = true }
                break
            }
        }
        if lineLen > 0 { endLine() }
        var text = decode(out)
        if clipped > 0 { text = expandMarkers(text) }
        return (text, clipped, truncated)
    }

    /// The last place at or before `n` where text can be cut without splitting a character, in UTF-8 and GB18030.
    private static func cutPoint(_ d: Data, _ n: Int) -> Int {
        let b = [UInt8](d.prefix(max(n, 0) + 1))
        var i = min(max(n, 0), b.count)
        let low = max(0, i - 1000)
        var k = i
        while k > low { if b[k - 1] < 0x30 { return k }; k -= 1 } // never part of a multi-byte character
        while i > 0, i < b.count, b[i] & 0xC0 == 0x80 { i -= 1 }
        return i
    }

    private static func expandMarkers(_ s: String) -> String {
        let parts = s.components(separatedBy: "\u{1}")
        var out = ""
        for (i, p) in parts.enumerated() {
            if i % 2 == 1, let n = Int(p) { out += " …〔此行过长，已省略 " + sizeText(n) + "〕" } else { out += p }
        }
        return out
    }
    private static func sizeText(_ n: Int) -> String {
        n >= 1 << 20 ? String(format: "%.1f MB", Double(n) / 1_048_576) : "\(max(1, n / 1024)) KB"
    }

    /// Checks a whole file without loading it into memory.
    static func isUTF8(_ url: URL) -> Bool {
        guard let fh = try? FileHandle(forReadingFrom: url) else { return false }
        defer { try? fh.close() }
        var carry = Data()
        while let chunk = try? fh.read(upToCount: 4 << 20), !chunk.isEmpty {
            var d = carry + chunk
            carry = Data()
            // Keep an incomplete character at the end for the next round.
            var k = d.count - 1, back = 0
            while k >= 0, back < 3, d[k] & 0xC0 == 0x80 { k -= 1; back += 1 }
            if k >= 0, d[k] >= 0xC0 {
                let need = d[k] >= 0xF0 ? 4 : d[k] >= 0xE0 ? 3 : 2
                if d.count - k < need { carry = d.subdata(in: k..<d.count); d = d.subdata(in: 0..<k) }
            }
            if String(data: d, encoding: .utf8) == nil { return false }
        }
        return carry.isEmpty
    }

    static func decode(_ data: Data) -> String {
        if data.starts(with: [0xEF, 0xBB, 0xBF]) { return String(decoding: data.dropFirst(3), as: UTF8.self) }
        if data.starts(with: [0xFF, 0xFE]) || data.starts(with: [0xFE, 0xFF]) {
            if let s = String(data: data, encoding: .utf16) { return s }
        }
        if let s = String(data: data, encoding: .utf8) { return s }
        let gb = CFStringConvertEncodingToNSStringEncoding(CFStringEncoding(CFStringEncodings.GB_18030_2000.rawValue))
        if let s = String(data: data, encoding: String.Encoding(rawValue: gb)) { return s }
        let big5 = CFStringConvertEncodingToNSStringEncoding(CFStringEncoding(CFStringEncodings.big5_HKSCS_1999.rawValue))
        if let s = String(data: data, encoding: String.Encoding(rawValue: big5)) { return s }
        return String(decoding: data, as: UTF8.self)
    }

    /// Obsidian-style lookup: `name` relative to `near`, then to `root`, then anywhere below `root` by file name.
    static func find(name: String, root: String, near: String) -> String? {
        let fm = FileManager.default
        var isDir: ObjCBool = false
        for base in [near, root] where !base.isEmpty {
            let p = ((base as NSString).appendingPathComponent(name) as NSString).standardizingPath
            if fm.fileExists(atPath: p, isDirectory: &isDir), !isDir.boolValue { return p }
        }
        guard !root.isEmpty else { return nil }
        let target = (name as NSString).lastPathComponent.lowercased()
        let suffix = "/" + name.lowercased()
        let skip: Set<String> = ["node_modules", ".git", ".obsidian", ".trash", "build", "dist", ".build"]
        guard let e = fm.enumerator(at: URL(fileURLWithPath: root), includingPropertiesForKeys: [.isDirectoryKey], options: [.skipsHiddenFiles, .skipsPackageDescendants]) else { return nil }
        var count = 0
        var best: String?
        for case let u as URL in e {
            count += 1
            if count > 50000 { break }
            if skip.contains(u.lastPathComponent) { e.skipDescendants(); continue }
            if u.lastPathComponent.lowercased() == target {
                let p = u.path
                if p.lowercased().hasSuffix(suffix) { return p }
                if best == nil { best = p }
            }
        }
        return best
    }
}

// MARK: - Watch a single file (handles atomic saves that replace the inode)

final class FileWatcher {
    private var source: DispatchSourceFileSystemObject?
    private let path: String
    private let onChange: () -> Void
    private var pending: DispatchWorkItem?

    init(path: String, onChange: @escaping () -> Void) {
        self.path = path
        self.onChange = onChange
        arm()
    }
    deinit { source?.cancel() }

    private func arm() {
        source?.cancel()
        let fd = open(path, O_EVTONLY)
        guard fd >= 0 else { return }
        let src = DispatchSource.makeFileSystemObjectSource(fileDescriptor: fd, eventMask: [.write, .extend, .delete, .rename, .attrib], queue: .main)
        src.setEventHandler { [weak self] in
            guard let self = self, let s = self.source else { return }
            let ev = s.data
            if ev.contains(.delete) || ev.contains(.rename) {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { [weak self] in self?.arm(); self?.fire() }
            } else { self.fire() }
        }
        src.setCancelHandler { close(fd) }
        source = src
        src.resume()
    }
    private func fire() {
        pending?.cancel()
        let w = DispatchWorkItem { [weak self] in self?.onChange() }
        pending = w
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1, execute: w)
    }
}

// MARK: - Watch a folder tree (FSEvents)

final class TreeWatcher {
    private var stream: FSEventStreamRef?
    private let onChange: () -> Void

    init(path: String, onChange: @escaping () -> Void) {
        self.onChange = onChange
        var ctx = FSEventStreamContext(version: 0, info: Unmanaged.passUnretained(self).toOpaque(), retain: nil, release: nil, copyDescription: nil)
        let cb: FSEventStreamCallback = { _, info, _, _, _, _ in
            guard let info = info else { return }
            Unmanaged<TreeWatcher>.fromOpaque(info).takeUnretainedValue().onChange()
        }
        guard let s = FSEventStreamCreate(kCFAllocatorDefault, cb, &ctx, [path] as CFArray,
                                          FSEventStreamEventId(kFSEventStreamEventIdSinceNow), 0.6,
                                          FSEventStreamCreateFlags(kFSEventStreamCreateFlagNoDefer)) else { return }
        stream = s
        FSEventStreamSetDispatchQueue(s, DispatchQueue.main)
        FSEventStreamStart(s)
    }
    deinit {
        if let s = stream {
            FSEventStreamStop(s)
            FSEventStreamInvalidate(s)
            FSEventStreamRelease(s)
        }
    }
}
