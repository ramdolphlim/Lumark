import AppKit
import WebKit
import UniformTypeIdentifiers

// MARK: - Web view with native drag & drop and window-drag support

final class LumarkWebView: WKWebView {
    var lastMouseDown: NSEvent?
    var onDropPath: ((String) -> Void)?

    override func mouseDown(with event: NSEvent) {
        lastMouseDown = event
        super.mouseDown(with: event)
    }

    // Accept files / folders dropped from Finder instead of letting WebKit navigate to them.
    private func fileURLs(_ info: NSDraggingInfo) -> [URL] {
        let opts: [NSPasteboard.ReadingOptionKey: Any] = [.urlReadingFileURLsOnly: true]
        return (info.draggingPasteboard.readObjects(forClasses: [NSURL.self], options: opts) as? [URL]) ?? []
    }
    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        if !fileURLs(sender).isEmpty { return .copy }
        return super.draggingEntered(sender)
    }
    override func draggingUpdated(_ sender: NSDraggingInfo) -> NSDragOperation {
        if !fileURLs(sender).isEmpty { return .copy }
        return super.draggingUpdated(sender)
    }
    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        let urls = fileURLs(sender)
        if let u = urls.first { onDropPath?(u.path); return true }
        return super.performDragOperation(sender)
    }
}

// MARK: - Window controller

final class MainWindowController: NSWindowController, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandlerWithReply {
    private var webView: LumarkWebView!
    private let scheme = LocalSchemeHandler()
    private var pending: [String]
    private var isReady = false
    private var recovered = false // the page process died (e.g. out of memory) and was reloaded
    private var fileWatcher: FileWatcher?
    private var treeWatcher: TreeWatcher?
    private var appearanceObserver: NSKeyValueObservation?
    private let defaults = UserDefaults.standard

    init(pending: [String]) {
        self.pending = pending
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 1180, height: 780),
            styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
            backing: .buffered, defer: false)
        window.titlebarAppearsTransparent = true
        window.titleVisibility = .hidden
        window.title = "Lumark"
        window.minSize = NSSize(width: 640, height: 420)
        window.collectionBehavior = [.fullScreenPrimary]
        window.tabbingMode = .disallowed
        window.isReleasedWhenClosed = false
        window.backgroundColor = NSColor(name: nil) { ap in
            ap.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
                ? NSColor(srgbRed: 0x26/255, green: 0x26/255, blue: 0x24/255, alpha: 1)
                : NSColor(srgbRed: 0xFA/255, green: 0xF9/255, blue: 0xF5/255, alpha: 1)
        }
        super.init(window: window)
        window.delegate = self
        setupWebView()
        if !window.setFrameUsingName("LumarkMain") { window.center() }
        window.setFrameAutosaveName("LumarkMain")
        layoutTrafficLights()
        appearanceObserver = NSApp.observe(\.effectiveAppearance, options: [.new]) { [weak self] app, _ in
            let dark = app.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            self?.js("Lumark.onAppearance(\(dark))")
            self?.scheduleTrafficLights()
        }
    }
    required init?(coder: NSCoder) { fatalError() }

    private func setupWebView() {
        let config = WKWebViewConfiguration()
        config.setURLSchemeHandler(scheme, forURLScheme: LocalSchemeHandler.scheme)
        config.userContentController.addScriptMessageHandler(self, contentWorld: .page, name: "lumark")
        if ProcessInfo.processInfo.environment["LUMARK_DEBUG"] != nil || defaults.bool(forKey: "DeveloperExtras") {
            config.preferences.setValue(true, forKey: "developerExtrasEnabled")
        }
        if #available(macOS 12.3, *) { config.preferences.isElementFullscreenEnabled = true }
        let wv = LumarkWebView(frame: window!.contentView!.bounds, configuration: config)
        wv.autoresizingMask = [.width, .height]
        wv.navigationDelegate = self
        wv.uiDelegate = self
        wv.allowsBackForwardNavigationGestures = false
        wv.allowsMagnification = false
        wv.setValue(false, forKey: "drawsBackground")
        wv.onDropPath = { [weak self] p in self?.open(path: p) }
        window!.contentView!.addSubview(wv)
        webView = wv
        wv.load(URLRequest(url: URL(string: "\(LocalSchemeHandler.scheme)://app/index.html")!))
    }

    // MARK: Traffic lights
    // Keep them inside a 52px bar (same height as the web top bar), 20pt from the left edge, vertically centered —
    // like apps with a unified toolbar. AppKit re-lays out the titlebar on appearance changes, full-screen exit,
    // title changes etc., so we watch the titlebar views' frames and re-apply whenever AppKit moves them back.
    private let titlebarHeight: CGFloat = 52
    private let trafficLightLeft: CGFloat = 20
    private var tlObserved: NSView?
    private var tlObservers: [NSObjectProtocol] = []
    private var tlBusy = false

    private func layoutTrafficLights() {
        guard !tlBusy, let w = window, !w.styleMask.contains(.fullScreen),
              let close = w.standardWindowButton(.closeButton),
              let mini = w.standardWindowButton(.miniaturizeButton),
              let zoom = w.standardWindowButton(.zoomButton),
              let titlebarView = close.superview,
              let container = titlebarView.superview else { return }
        tlBusy = true
        defer { tlBusy = false }
        observeTitlebar(container: container, titlebarView: titlebarView, buttons: [close, mini, zoom])
        let btnH = close.frame.height
        var f = container.frame
        if f.height != titlebarHeight || f.origin.y != w.frame.height - titlebarHeight {
            f.size.height = titlebarHeight
            f.origin.y = w.frame.height - titlebarHeight
            container.frame = f
        }
        let space = max(mini.frame.minX - close.frame.minX, 20)
        let y = ((titlebarHeight - btnH) / 2).rounded()
        for (i, b) in [close, mini, zoom].enumerated() {
            let o = NSPoint(x: trafficLightLeft + CGFloat(i) * space, y: y)
            if b.frame.origin != o { b.setFrameOrigin(o) }
        }
    }
    private func observeTitlebar(container: NSView, titlebarView: NSView, buttons: [NSView]) {
        guard tlObserved !== container else { return }
        tlObservers.forEach { NotificationCenter.default.removeObserver($0) }
        tlObservers.removeAll()
        tlObserved = container
        for v in [container, titlebarView] + buttons {
            v.postsFrameChangedNotifications = true
            tlObservers.append(NotificationCenter.default.addObserver(forName: NSView.frameDidChangeNotification, object: v, queue: .main) { [weak self] _ in
                self?.scheduleTrafficLights()
            })
        }
    }
    private func scheduleTrafficLights() {
        DispatchQueue.main.async { [weak self] in self?.layoutTrafficLights() }
    }
    func windowDidResize(_ notification: Notification) { layoutTrafficLights() }
    func windowDidExitFullScreen(_ notification: Notification) {
        layoutTrafficLights(); scheduleTrafficLights()
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) { [weak self] in self?.layoutTrafficLights() }
        js("Lumark.onFullScreen(false)")
    }
    func windowWillEnterFullScreen(_ notification: Notification) { js("Lumark.onFullScreen(true)") }
    func windowWillExitFullScreen(_ notification: Notification) { js("Lumark.onFullScreen(false)") }
    func windowDidBecomeKey(_ notification: Notification) { layoutTrafficLights() }
    func windowDidResignKey(_ notification: Notification) { scheduleTrafficLights() }

    // MARK: Public
    func open(path: String) {
        NSDocumentController.shared.noteNewRecentDocumentURL(URL(fileURLWithPath: path))
        if isReady { js("Lumark.onOpenPath(\(jsonString(path)))") } else { pending.append(path) }
        window?.makeKeyAndOrderFront(nil)
    }
    func sendMenu(_ action: String) { js("Lumark.onMenu(\(jsonString(action)))") }

    func pickAndOpen() {
        if let p = runOpenPanel(files: true, title: "打开文件或文件夹") { open(path: p) }
    }

    func printDocument() {
        guard let w = window else { return }
        let info = NSPrintInfo.shared.copy() as! NSPrintInfo
        info.topMargin = 36; info.bottomMargin = 36; info.leftMargin = 36; info.rightMargin = 36
        info.isHorizontallyCentered = false
        info.isVerticallyCentered = false
        let op = webView.printOperation(with: info)
        op.showsPrintPanel = true
        op.showsProgressPanel = true
        op.view?.frame = webView.bounds
        op.runModal(for: w, delegate: nil, didRun: nil, contextInfo: nil)
    }

    private func runOpenPanel(files: Bool, title: String) -> String? {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = files
        panel.allowsMultipleSelection = false
        panel.message = title
        panel.prompt = "打开"
        if files {
            panel.allowedContentTypes = ["md", "markdown", "mdown", "mkd", "mkdn", "mdx", "txt", "html", "htm", "xhtml"].compactMap { UTType(filenameExtension: $0) }
        }
        return panel.runModal() == .OK ? panel.url?.path : nil
    }

    // MARK: JS helpers
    private func js(_ code: String) {
        guard isReady else { return }
        webView.evaluateJavaScript(code, completionHandler: nil)
    }
    private func jsonString(_ s: String) -> String {
        let data = try? JSONSerialization.data(withJSONObject: [s], options: [])
        let arr = data.flatMap { String(data: $0, encoding: .utf8) } ?? "[\"\"]"
        return String(arr.dropFirst().dropLast())
    }

    // MARK: Bridge
    func userContentController(_ ucc: WKUserContentController, didReceive message: WKScriptMessage, replyHandler: @escaping (Any?, String?) -> Void) {
        // Only the app page itself (main frame, app host) may use the bridge.
        guard message.frameInfo.isMainFrame,
              message.frameInfo.request.url?.host == "app",
              let body = message.body as? [String: Any],
              let cmd = body["cmd"] as? String else { replyHandler(nil, "denied"); return }
        let str = { (k: String) -> String in (body[k] as? String) ?? "" }
        switch cmd {
        case "getState":
            let dark = NSApp.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            let p = pending; pending.removeAll()
            let version = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "0.0.5"
            replyHandler([
                "settings": defaults.string(forKey: "settings") ?? NSNull(),
                "session": defaults.string(forKey: "session") ?? NSNull(),
                "pending": p,
                "systemDark": dark,
                "version": version,
                "recovered": recovered,
            ], nil)
            recovered = false
        case "ready":
            isReady = true
            replyHandler(true, nil)
            if let last = pending.last { pending.removeAll(); js("Lumark.onOpenPath(\(jsonString(last)))") }
        case "saveSettings":
            defaults.set(str("json"), forKey: "settings"); replyHandler(true, nil)
        case "saveSession":
            defaults.set(str("json"), forKey: "session"); replyHandler(true, nil)
        case "stat":
            replyHandler(FS.stat(str("path")), nil)
        case "listDir":
            replyHandler(FS.list(str("path"), showHidden: (body["showHidden"] as? Bool) ?? false), nil)
        case "readFile":
            let path = FS.expand(str("path"))
            scheme.allow(directory: (path as NSString).deletingLastPathComponent)
            let mode = str("mode")
            DispatchQueue.global(qos: .userInitiated).async {
                let res = FS.read(path, mode: mode)
                DispatchQueue.main.async { replyHandler(res, nil) }
            }
        case "findFile":
            replyHandler(FS.find(name: str("name"), root: FS.expand(str("root")), near: FS.expand(str("near"))) ?? NSNull(), nil)
        case "setRoot":
            let root = FS.expand(str("path"))
            scheme.allow(directory: root, resetTo: true)
            treeWatcher = TreeWatcher(path: root) { [weak self] in self?.js("Lumark.onTreeChanged()") }
            NSDocumentController.shared.noteNewRecentDocumentURL(URL(fileURLWithPath: root))
            replyHandler(true, nil)
        case "watch":
            let path = FS.expand(str("path"))
            fileWatcher = FileWatcher(path: path) { [weak self] in
                guard let self = self else { return }
                self.js("Lumark.onFileChanged(\(self.jsonString(path)))")
            }
            replyHandler(true, nil)
        case "unwatch":
            fileWatcher = nil; replyHandler(true, nil)
        case "pickFolder":
            replyHandler(runOpenPanel(files: false, title: "选择默认文件夹") ?? NSNull(), nil)
        case "pickOpen":
            replyHandler(runOpenPanel(files: true, title: "打开文件或文件夹") ?? NSNull(), nil)
        case "openExternal":
            if let u = URL(string: str("url")), let s = u.scheme?.lowercased(), ["http", "https", "mailto", "tel", "ftp"].contains(s) {
                NSWorkspace.shared.open(u)
            }
            replyHandler(true, nil)
        case "openWithSystem":
            NSWorkspace.shared.open(URL(fileURLWithPath: FS.expand(str("path")))); replyHandler(true, nil)
        case "reveal":
            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: FS.expand(str("path")))]); replyHandler(true, nil)
        case "closeWindow":
            window?.performClose(nil); replyHandler(true, nil)
        case "toggleFullScreen":
            window?.toggleFullScreen(nil); replyHandler(true, nil)
        case "exitFullScreen":
            if window?.styleMask.contains(.fullScreen) == true { window?.toggleFullScreen(nil) }
            replyHandler(true, nil)
        case "dragWindow":
            if let e = webView.lastMouseDown { window?.performDrag(with: e) }
            replyHandler(true, nil)
        case "zoomWindow":
            let action = UserDefaults.standard.string(forKey: "AppleActionOnDoubleClick") ?? "Maximize"
            if action == "Minimize" { window?.performMiniaturize(nil) } else if action != "None" { window?.performZoom(nil) }
            replyHandler(true, nil)
        case "setAppearance":
            switch str("mode") {
            case "light": NSApp.appearance = NSAppearance(named: .aqua)
            case "dark": NSApp.appearance = NSAppearance(named: .darkAqua)
            default: NSApp.appearance = nil
            }
            scheduleTrafficLights()
            replyHandler(true, nil)
        case "defaultApps":
            replyHandler(DefaultApps.status(), nil)
        case "setDefaultApps":
            DefaultApps.claim { replyHandler($0, nil) }
        case "setAppIcon":
            replyHandler(AppIcon.apply(dark: str("style") == "dark"), nil)
        case "setTitle":
            window?.title = str("title")
            let p = str("path")
            window?.representedURL = p.isEmpty ? nil : URL(fileURLWithPath: p)
            scheduleTrafficLights()
            replyHandler(true, nil)
        default:
            replyHandler(nil, "unknown command \(cmd)")
        }
    }

    // MARK: Navigation policy
    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { decisionHandler(.cancel); return }
        let s = url.scheme?.lowercased() ?? ""
        let isMain = action.targetFrame?.isMainFrame ?? false
        if isMain {
            // The top-level page must always be the app shell.
            if s == LocalSchemeHandler.scheme && url.host == "app" { decisionHandler(.allow); return }
            openOutside(url); decisionHandler(.cancel); return
        }
        // Sub-frames (HTML documents, embeds): follow clicked web links in the browser, allow everything else.
        if action.navigationType == .linkActivated && ["http", "https", "mailto", "tel"].contains(s) {
            openOutside(url); decisionHandler(.cancel); return
        }
        decisionHandler(.allow)
    }
    private func openOutside(_ url: URL) {
        let s = url.scheme?.lowercased() ?? ""
        if ["http", "https", "mailto", "tel", "ftp"].contains(s) { NSWorkspace.shared.open(url) }
    }
    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let u = action.request.url { openOutside(u) }
        return nil
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        isReady = false
        recovered = true
        webView.reload()
    }
    // JS alert/confirm inside HTML documents
    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let a = NSAlert(); a.messageText = message; a.addButton(withTitle: "好")
        if let w = window { a.beginSheetModal(for: w) { _ in completionHandler() } } else { a.runModal(); completionHandler() }
    }
    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let a = NSAlert(); a.messageText = message; a.addButton(withTitle: "好"); a.addButton(withTitle: "取消")
        if let w = window { a.beginSheetModal(for: w) { r in completionHandler(r == .alertFirstButtonReturn) } } else { completionHandler(a.runModal() == .alertFirstButtonReturn) }
    }
}
