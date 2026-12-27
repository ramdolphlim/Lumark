# 更新日志

## 0.0.4 — 2026-12-27

- 设置 → 文件新增 **默认打开方式**：一键把 Lumark 设为 .md / .html 的默认程序，并显示当前默认程序。macOS 会弹出系统确认；Windows 上如果已经选过其他程序，会打开系统的“默认应用”页由你确认（系统不允许应用代改）
- 设置 → 外观新增 **应用图标**：白天 / 暗夜两款，macOS 更换程序坞与访达图标，Windows 更换窗口、任务栏与快捷方式图标
- Windows 卸载时会还原由 Lumark 改动的默认打开方式

## 0.0.3 — 2026-12-27

- **全新 logo「光与页」**：弧形的 L 是翻起的书页，圆点是光源；macOS 与 Windows 应用图标同步更换
- 32 px 及以下使用单独绘制的加粗图形，任务栏和文件列表里更清楚
- `design/logo/` 提供浅色、深色、透明底、单色四种 SVG
- 构建脚本补上可执行权限，可直接运行 `./build.sh`

## 0.0.2 — 2026-11-28

- **新增 Windows 版**（Windows 10 / 11 x64）：Go + WebView2 外壳，与 macOS 共用同一套界面；提供 `.exe` 安装包（按用户安装、无需管理员权限、可选桌面快捷方式与“打开方式”关联、带卸载程序）
- Windows 版支持拖放文件 / 文件夹、单实例（双击文件在已打开的窗口里打开）、文件变更自动刷新、跟随系统明暗的标题栏、F11 沉浸全屏
- macOS 提供 `.dmg` 安装镜像；App 改为通用二进制（Apple 芯片 macOS 12+，Intel macOS 13+）
- HTML 文档里的网页链接和 `window.open` 统一交给系统浏览器打开
- 界面字体补充 Windows 字体（Segoe UI、微软雅黑、Cascadia Mono / Consolas）
- 版本号统一由根目录 `VERSION` 文件管理

## 0.0.1 — 2026-11-28

首个公开版本。

- 原生 Swift + WKWebView 的 macOS Markdown / HTML 阅读器，两栏布局、多标签页、明暗主题、沉浸全屏
- Markdown：GFM、脚注、Front Matter、KaTeX 公式、Mermaid、代码高亮、GitHub 提示块与 Obsidian Callout、双链、Typora 扩展语法
- HTML 文件按真实网页渲染并生成大纲
- 文件 / 文件夹变更自动刷新
