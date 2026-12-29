import Foundation
import WebKit
import UniformTypeIdentifiers

/// Serves the app shell (lumark://app/...) from the bundle and local files (lumark://file/<abs path>).
final class LocalSchemeHandler: NSObject, WKURLSchemeHandler {
    static let scheme = "lumark"
    private var allowed: [String] = []
    private var stopped = Set<ObjectIdentifier>()
    private let queue = DispatchQueue(label: "lumark.scheme", qos: .userInitiated, attributes: .concurrent)
    private lazy var webRoot: URL = Bundle.main.resourceURL!.appendingPathComponent("web", isDirectory: true)
    private lazy var helperScript: Data = {
        let js = (try? Data(contentsOf: webRoot.appendingPathComponent("frame-helper.js"))) ?? Data()
        return Data("\n<script>".utf8) + js + Data("</script>\n".utf8)
    }()

    private static let mediaExt: Set<String> = ["png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "avif", "heic", "ico", "tif", "tiff",
                                                "mp4", "mov", "m4v", "webm", "mp3", "m4a", "wav", "ogg", "flac", "aac",
                                                "woff", "woff2", "ttf", "otf", "css"]

    /// Files are only served from folders the user opened (plus media anywhere, e.g. Typora's image folders).
    func allow(directory: String, resetTo: Bool = false) {
        let d = directory.hasSuffix("/") ? directory : directory + "/"
        if resetTo { allowed = [d] } else if !allowed.contains(where: { d.hasPrefix($0) }) { allowed.append(d) }
    }

    func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
        guard let url = task.request.url else { return fail(task, 400) }
        let host = url.host ?? ""
        var path = url.path
        let id = ObjectIdentifier(task)
        let fileURL: URL
        switch host {
        case "app":
            if path.isEmpty || path == "/" { path = "/index.html" }
            let u = webRoot.appendingPathComponent(String(path.dropFirst())).standardizedFileURL
            guard u.path.hasPrefix(webRoot.standardizedFileURL.path) else { return fail(task, 403) }
            fileURL = u
        case "file", "home":
            let full = host == "home" ? (NSHomeDirectory() as NSString).appendingPathComponent(path) : path
            let std = (full as NSString).standardizingPath
            let ext = (std as NSString).pathExtension.lowercased()
            guard Self.mediaExt.contains(ext) || allowed.contains(where: { std.hasPrefix($0) }) else { return fail(task, 403) }
            fileURL = URL(fileURLWithPath: std)
        default:
            return fail(task, 404)
        }
        let inject = host != "app" && (url.query ?? "").contains("mdr=1") && ["html", "htm", "xhtml"].contains(fileURL.pathExtension.lowercased())
        let helper = inject ? helperScript : Data()
        // Files are passed on in pieces, so size does not matter here: an HTML document may be hundreds of MB.
        queue.async { [weak self] in
            /// Runs on the main thread unless the page has cancelled the request.
            func onMain(_ body: @escaping (LocalSchemeHandler) -> Void) -> Bool {
                DispatchQueue.main.sync {
                    guard let self = self, self.stopped.remove(id) == nil else { return false }
                    body(self)
                    return true
                }
            }
            guard let fh = try? FileHandle(forReadingFrom: fileURL), let end = try? fh.seekToEnd(), (try? fh.seek(toOffset: 0)) != nil else {
                _ = onMain { $0.fail(task, 404) }
                return
            }
            defer { try? fh.close() }
            var mime = Self.mimeType(for: fileURL)
            if mime.hasPrefix("text/") || mime == "application/javascript" || mime == "image/svg+xml" {
                // Declare UTF-8 only when it is valid UTF-8, otherwise let <meta charset> decide (GBK etc.).
                if FS.isUTF8(fileURL) { mime += "; charset=utf-8" }
            }
            var left = Int(end)
            let headers = ["Content-Type": mime, "Content-Length": String(left + helper.count), "Cache-Control": "no-store", "Access-Control-Allow-Origin": "*"]
            let resp = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: headers)!
            guard onMain({ _ in task.didReceive(resp) }) else { return }
            while left > 0 {
                let more = autoreleasepool { () -> Bool in
                    guard let chunk = try? fh.read(upToCount: min(left, 2 << 20)), !chunk.isEmpty else { left = 0; return true }
                    left -= chunk.count
                    return onMain { _ in task.didReceive(chunk) }
                }
                if !more { return }
            }
            _ = onMain { _ in
                if !helper.isEmpty { task.didReceive(helper) }
                task.didFinish()
            }
        }
    }

    func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) {
        stopped.insert(ObjectIdentifier(task))
    }

    private func fail(_ task: WKURLSchemeTask, _ code: Int) {
        guard let url = task.request.url else { return }
        let resp = HTTPURLResponse(url: url, statusCode: code, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "text/plain"])!
        task.didReceive(resp)
        task.didReceive(Data())
        task.didFinish()
    }

    static func mimeType(for url: URL) -> String {
        let ext = url.pathExtension.lowercased()
        switch ext {
        case "html", "htm": return "text/html"
        case "xhtml": return "application/xhtml+xml"
        case "js", "mjs": return "application/javascript"
        case "css": return "text/css"
        case "json", "map": return "application/json"
        case "svg": return "image/svg+xml"
        case "md", "markdown", "txt": return "text/plain"
        case "woff2": return "font/woff2"
        case "woff": return "font/woff"
        default: break
        }
        return UTType(filenameExtension: ext)?.preferredMIMEType ?? "application/octet-stream"
    }
}
