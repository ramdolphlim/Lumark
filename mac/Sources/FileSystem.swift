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

    static func read(_ path: String) -> [String: Any] {
        let url = URL(fileURLWithPath: path)
        guard let attrs = try? FileManager.default.attributesOfItem(atPath: path) else { return ["error": "无法读取：\(url.lastPathComponent)"] }
        let size = (attrs[.size] as? NSNumber)?.intValue ?? 0
        if size > 50 * 1024 * 1024 { return ["error": "文件过大（\(size / 1024 / 1024) MB）"] }
        guard let data = try? Data(contentsOf: url) else { return ["error": "没有权限读取：\(url.lastPathComponent)"] }
        let mtime = ((attrs[.modificationDate] as? Date)?.timeIntervalSince1970 ?? 0) * 1000
        return ["text": decode(data), "mtime": mtime]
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
