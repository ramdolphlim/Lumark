import AppKit
import UniformTypeIdentifiers

// MARK: - Default app for .md / .html

enum DefaultApps {
    /// The types macOS resolves our extensions to (another app may have declared its own Markdown type).
    private static let markdown = types(["md", "markdown"], extra: "net.daringfireball.markdown")
    private static let html = types(["html", "htm"], extra: nil)

    private static func types(_ exts: [String], extra: String?) -> [UTType] {
        var out: [UTType] = []
        for t in exts.compactMap({ UTType(filenameExtension: $0) }) + [extra.flatMap { UTType($0) }].compactMap({ $0 }) where !out.contains(t) {
            out.append(t)
        }
        return out
    }

    private static func isOurs(_ t: UTType) -> Bool {
        guard let u = NSWorkspace.shared.urlForApplication(toOpen: t) else { return false }
        return Bundle(url: u)?.bundleIdentifier == Bundle.main.bundleIdentifier
    }
    private static func appName(_ t: UTType?) -> String {
        guard let t = t, let u = NSWorkspace.shared.urlForApplication(toOpen: t) else { return "" }
        return FileManager.default.displayName(atPath: u.path).replacingOccurrences(of: ".app", with: "")
    }

    static func status() -> [String: Any] {
        ["md": markdown.allSatisfy(isOurs), "html": html.allSatisfy(isOurs),
         "mdApp": appName(markdown.first), "htmlApp": appName(html.first)]
    }

    /// Makes Lumark the default for every type it is not the default for yet. macOS may ask the user to confirm (HTML).
    static func claim(done: @escaping ([String: Any]) -> Void) {
        if AppLocation.isTemporary {
            var s = status(); s["error"] = "请先把 Lumark 拖进“应用程序”文件夹，再从那里打开"
            done(s); return
        }
        var rest = (markdown + html).filter { !isOurs($0) }
        func next() {
            guard !rest.isEmpty else { done(status()); return }
            let t = rest.removeFirst()
            NSWorkspace.shared.setDefaultApplication(at: Bundle.main.bundleURL, toOpen: t) { err in
                if let err = err { NSLog("setDefaultApplication %@: %@", t.identifier, err.localizedDescription) }
                DispatchQueue.main.async { next() }
            }
        }
        next()
    }
}

// MARK: - Light / dark app icon

enum AppIcon {
    private static var bundlePath: String { Bundle.main.bundlePath }
    private static var hasCustomIcon: Bool { FileManager.default.fileExists(atPath: bundlePath + "/Icon\r") }

    /// Shows the icon in the Dock now, and stores it on the app so Finder and the Dock keep it when Lumark is not running.
    /// Returns false if it could not be stored (e.g. no write access to the app).
    @discardableResult
    static func apply(dark: Bool) -> Bool {
        let image = dark ? Bundle.main.image(forResource: "AppIconDark") : nil
        NSApp.applicationIconImage = image
        if dark == hasCustomIcon { return true }
        if AppLocation.isTemporary { return false }
        return NSWorkspace.shared.setIcon(image, forFile: bundlePath, options: [])
    }

    /// The choice lives in the page's settings JSON; an app update replaces the bundle, so re-apply it on launch.
    static func applySaved() {
        let json = UserDefaults.standard.string(forKey: "settings") ?? "{}"
        let s = (try? JSONSerialization.jsonObject(with: Data(json.utf8))) as? [String: Any]
        let dark = (s?["appIcon"] as? String) == "dark"
        if dark || hasCustomIcon { apply(dark: dark) }
    }
}

enum AppLocation {
    /// Running from the DMG or from a Gatekeeper translocation path: this location will not exist later.
    static var isTemporary: Bool {
        let u = Bundle.main.bundleURL
        if u.path.contains("/AppTranslocation/") { return true }
        return (try? u.resourceValues(forKeys: [.volumeIsReadOnlyKey]))?.volumeIsReadOnly ?? false
    }
}
