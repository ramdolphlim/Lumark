import AppKit

final class AppDelegate: NSObject, NSApplicationDelegate {
    var controller: MainWindowController?
    private var pendingPaths: [String] = []

    func applicationWillFinishLaunching(_ notification: Notification) {
        NSApp.mainMenu = MenuBuilder.build(target: self)
        AppIcon.applySaved()
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        let c = MainWindowController(pending: pendingPaths)
        pendingPaths.removeAll()
        controller = c
        c.showWindow(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func application(_ application: NSApplication, open urls: [URL]) {
        let paths = urls.filter { $0.isFileURL }.map { $0.path }
        guard !paths.isEmpty else { return }
        if let c = controller { c.open(path: paths.last!) } else { pendingPaths.append(contentsOf: paths) }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool { true }

    // MARK: Menu actions
    @objc func menuOpen(_ sender: Any?) { controller?.pickAndOpen() }
    @objc func menuAction(_ sender: NSMenuItem) {
        guard let action = sender.representedObject as? String else { return }
        controller?.sendMenu(action)
    }
    @objc func menuPrint(_ sender: Any?) { controller?.printDocument() }
    @objc func menuOpenRecent(_ sender: NSMenuItem) {
        if let path = sender.representedObject as? String { controller?.open(path: path) }
    }
}

enum MenuBuilder {
    static func build(target: AppDelegate) -> NSMenu {
        let main = NSMenu()
        let appName = "Lumark"

        // App
        let appItem = NSMenuItem(); main.addItem(appItem)
        let appMenu = NSMenu(title: appName); appItem.submenu = appMenu
        appMenu.addItem(withTitle: "关于 \(appName)", action: #selector(NSApplication.orderFrontStandardAboutPanel(_:)), keyEquivalent: "")
        appMenu.addItem(.separator())
        appMenu.addItem(item("设置…", ",", [.command], "settings", target))
        appMenu.addItem(.separator())
        let services = NSMenuItem(title: "服务", action: nil, keyEquivalent: "")
        let servicesMenu = NSMenu(); services.submenu = servicesMenu; NSApp.servicesMenu = servicesMenu
        appMenu.addItem(services)
        appMenu.addItem(.separator())
        appMenu.addItem(withTitle: "隐藏 \(appName)", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        let hideOthers = appMenu.addItem(withTitle: "隐藏其他", action: #selector(NSApplication.hideOtherApplications(_:)), keyEquivalent: "h")
        hideOthers.keyEquivalentModifierMask = [.command, .option]
        appMenu.addItem(withTitle: "全部显示", action: #selector(NSApplication.unhideAllApplications(_:)), keyEquivalent: "")
        appMenu.addItem(.separator())
        appMenu.addItem(withTitle: "退出 \(appName)", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")

        // File
        let fileItem = NSMenuItem(); main.addItem(fileItem)
        let fileMenu = NSMenu(title: "文件"); fileItem.submenu = fileMenu
        let open = NSMenuItem(title: "打开…", action: #selector(AppDelegate.menuOpen(_:)), keyEquivalent: "o"); open.target = target
        fileMenu.addItem(open)
        let recentItem = NSMenuItem(title: "最近打开", action: nil, keyEquivalent: "")
        let recentMenu = NSMenu(title: "最近打开"); recentItem.submenu = recentMenu
        recentMenu.delegate = RecentMenuDelegate.shared
        RecentMenuDelegate.shared.target = target
        fileMenu.addItem(recentItem)
        fileMenu.addItem(.separator())
        fileMenu.addItem(item("重新载入", "r", [.command], "reload", target))
        fileMenu.addItem(.separator())
        let pr = NSMenuItem(title: "打印 / 导出 PDF…", action: #selector(AppDelegate.menuPrint(_:)), keyEquivalent: "p"); pr.target = target
        fileMenu.addItem(pr)
        fileMenu.addItem(.separator())
        fileMenu.addItem(item("关闭标签页", "w", [.command], "closeTab", target))
        let closeWin = fileMenu.addItem(withTitle: "关闭窗口", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        closeWin.keyEquivalentModifierMask = [.command, .shift]

        // Edit
        let editItem = NSMenuItem(); main.addItem(editItem)
        let editMenu = NSMenu(title: "编辑"); editItem.submenu = editMenu
        editMenu.addItem(withTitle: "撤销", action: Selector(("undo:")), keyEquivalent: "z")
        let redo = editMenu.addItem(withTitle: "重做", action: Selector(("redo:")), keyEquivalent: "z"); redo.keyEquivalentModifierMask = [.command, .shift]
        editMenu.addItem(.separator())
        editMenu.addItem(withTitle: "剪切", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        editMenu.addItem(withTitle: "拷贝", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        editMenu.addItem(withTitle: "粘贴", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        editMenu.addItem(withTitle: "全选", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")

        // View
        let viewItem = NSMenuItem(); main.addItem(viewItem)
        let viewMenu = NSMenu(title: "显示"); viewItem.submenu = viewMenu
        viewMenu.addItem(item("源码 / 渲染", "/", [.command], "toggleSource", target))
        viewMenu.addItem(item("明亮 / 暗夜", "l", [.command, .shift], "toggleTheme", target))
        viewMenu.addItem(.separator())
        viewMenu.addItem(item("显示 / 隐藏侧栏", "\\", [.command], "toggleSidebar", target))
        viewMenu.addItem(item("显示 / 隐藏大纲", "o", [.command, .shift], "toggleOutline", target))
        viewMenu.addItem(.separator())
        viewMenu.addItem(item("放大字号", "=", [.command], "zoomIn", target))
        viewMenu.addItem(item("缩小字号", "-", [.command], "zoomOut", target))
        viewMenu.addItem(item("实际大小", "0", [.command], "zoomReset", target))
        viewMenu.addItem(.separator())
        viewMenu.addItem(item("沉浸全屏", "f", [.command, .control], "fullscreen", target))

        // Window
        let winItem = NSMenuItem(); main.addItem(winItem)
        let winMenu = NSMenu(title: "窗口"); winItem.submenu = winMenu
        winMenu.addItem(withTitle: "最小化", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
        winMenu.addItem(withTitle: "缩放", action: #selector(NSWindow.performZoom(_:)), keyEquivalent: "")
        winMenu.addItem(.separator())
        winMenu.addItem(item("显示下一个标签页", "]", [.command, .shift], "nextTab", target))
        winMenu.addItem(item("显示上一个标签页", "[", [.command, .shift], "prevTab", target))
        for n in 1...9 {
            winMenu.addItem(item(n == 9 ? "最后一个标签页" : "标签页 \(n)", "\(n)", [.command], "tab\(n)", target))
        }
        NSApp.windowsMenu = winMenu

        return main
    }

    private static func item(_ title: String, _ key: String, _ mods: NSEvent.ModifierFlags, _ action: String, _ target: AppDelegate) -> NSMenuItem {
        let i = NSMenuItem(title: title, action: #selector(AppDelegate.menuAction(_:)), keyEquivalent: key)
        i.keyEquivalentModifierMask = mods
        i.representedObject = action
        i.target = target
        return i
    }
}

final class RecentMenuDelegate: NSObject, NSMenuDelegate {
    static let shared = RecentMenuDelegate()
    weak var target: AppDelegate?
    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let urls = NSDocumentController.shared.recentDocumentURLs
        if urls.isEmpty {
            let none = NSMenuItem(title: "无", action: nil, keyEquivalent: ""); none.isEnabled = false
            menu.addItem(none)
        }
        for u in urls {
            let i = NSMenuItem(title: u.lastPathComponent, action: #selector(AppDelegate.menuOpenRecent(_:)), keyEquivalent: "")
            i.representedObject = u.path
            i.target = target
            i.toolTip = u.path
            let icon = NSWorkspace.shared.icon(forFile: u.path); icon.size = NSSize(width: 16, height: 16)
            i.image = icon
            menu.addItem(i)
        }
        menu.addItem(.separator())
        menu.addItem(withTitle: "清除菜单", action: #selector(NSDocumentController.clearRecentDocuments(_:)), keyEquivalent: "")
    }
}
