# Lumark · 轻量 Markdown / HTML 阅读器（macOS / Windows）

![version](https://img.shields.io/badge/version-0.0.5-D97757) ![macOS](https://img.shields.io/badge/macOS-12%2B-lightgrey) ![Windows](https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4) ![license](https://img.shields.io/badge/license-MIT-blue)

界面参考 Claude 桌面端：两栏布局（左侧目录、右侧阅读区），除窗口按钮外只有 4 个按钮。下面写的是 macOS 快捷键，Windows 上把 ⌘ 换成 Ctrl 即可（例外见“Windows 版”一节）。

| 位置 | 按钮 | 快捷键 |
| --- | --- | --- |
| 右上 | 明亮 / 暗夜切换 | ⇧⌘L |
| 右上 | 沉浸全屏（Esc 退出） | ⌃⌘F |
| 右下 | 源码 / 渲染切换 | ⌘/ |
| 左下 | 设置 | ⌘, |

顶部是标签页：每打开一个文件就多一个标签，⌘W 关闭标签页，⇧⌘] / ⇧⌘[ 或 ⌃Tab 切换，⌘1–⌘9 直接跳转，中键点击也能关闭。下次启动会恢复上次的标签页。

其它操作：⌘O 打开文件或文件夹（也可拖进窗口、或在访达里“打开方式 → Lumark”），⌘R 重新载入，⌘\ 隐藏侧栏，⇧⌘O 隐藏大纲，⌘+ / ⌘- / ⌘0 调字号，⌘P 打印或导出 PDF。左侧目录里右键文件可在访达中显示。

## 下载

到 [Releases](https://github.com/ramdolphlim/Lumark/releases/latest) 下载：

| 系统 | 文件 | 安装 |
| --- | --- | --- |
| macOS 12+（Apple 芯片）/ macOS 13+（Intel） | `Lumark-0.0.5-macOS.dmg` | 打开 DMG，把 Lumark 拖进“应用程序” |
| Windows 10 / 11（64 位） | `Lumark-0.0.5-Windows-x64-Setup.exe` | 双击安装，无需管理员权限 |

- **macOS**：首次打开如果提示“无法验证开发者”，在访达里右键 Lumark.app → 打开（本地自签名，未做 Apple 公证）。
- **Windows**：安装包没有代码签名，SmartScreen 可能提示“已保护你的电脑”，点“更多信息 → 仍要运行”。需要 Microsoft Edge WebView2 运行时（Windows 11 和更新过的 Windows 10 都已自带，缺少时安装程序会提示下载）。

## Windows 版

和 macOS 版共用同一套界面（`web/`），外壳换成 Go + 系统自带的 WebView2，安装包约 4 MB。

- 使用 Windows 自带标题栏（会跟随明暗主题变色），没有菜单栏，所有操作走快捷键：
  Ctrl+O 打开文件 · **Ctrl+Alt+O 打开文件夹** · Ctrl+W 关闭标签页 · Ctrl+Shift+W 关闭窗口 · Ctrl+/ 源码 / 渲染 · Ctrl+Shift+L 明暗 · **F11 沉浸全屏** · Ctrl+\ 侧栏 · Ctrl+Shift+O 大纲 · Ctrl+= / Ctrl+- / Ctrl+0 字号 · Ctrl+, 设置 · Ctrl+R 或 F5 重新载入 · Ctrl+P 打印 · Ctrl+Tab、Ctrl+PageUp/PageDown、Ctrl+1–9 切换标签页。
- 安装时可选：桌面快捷方式；把 Lumark 加入 .md / .html 的“打开方式”，以及文件夹右键“用 Lumark 打开”（安装时不会改动默认打开程序，可在 Lumark 的 设置 → 文件 → 默认打开方式 里一键设置）。
- 可以把文件或文件夹拖进窗口；已经开着 Lumark 时再双击文件，会在原窗口里打开。
- 设置保存在 `%APPDATA%\Lumark`；卸载时可选择是否一并删除。

## 从源码编译

**macOS**：只需要 Xcode 命令行工具（不需要完整 Xcode）。

```bash
xcode-select --install     # 第一次才需要
cd mac
bash build.sh              # 生成 mac/build/Lumark.app（通用二进制）
bash build.sh --install    # 同时安装到 /Applications
bash build.sh --dmg        # 同时生成 mac/build/Lumark-<版本>-macOS.dmg
```

**Windows**：需要 Go 1.26+ 和 NSIS（`makensis`）。在 macOS / Linux 上也能交叉编译：

```bash
brew install go makensis   # macOS；Windows 上用 winget / choco 安装 Go 和 NSIS，在 Git Bash 里运行
cd windows
bash build.sh              # 生成 windows/dist/Lumark.exe 与 Lumark-<版本>-Windows-x64-Setup.exe
```

`cd windows && go run . -web ../web -platform windows ../samples` 会在 macOS 上启动 Windows 版的同一套后端，并打印一个地址，用浏览器打开即可调试。

版本号统一写在根目录的 `VERSION` 文件里。

## 技术选型

- **macOS：原生 Swift + 系统 WKWebView**；**Windows：Go + 系统 WebView2**。都不打包浏览器内核（对比 Electron 约 150 MB），App 体积约 8–14 MB，其中 Mermaid 占 5.7 MB 且只在文档含图表时才加载。
- 渲染引擎：markdown-it（CommonMark + GFM）+ KaTeX + Mermaid + highlight.js + DOMPurify，全部离线内置。

## Markdown 兼容性

GFM 表格、任务列表、删除线、自动链接 · 脚注 · YAML Front Matter（以属性表显示）· `$行内$` / `$$块级$$` / ```math 公式 · Mermaid · 代码高亮（190+ 语言）· 内嵌 HTML（details、kbd、对齐、iframe 视频等）· GitHub 提示块 `> [!NOTE]` 与 Obsidian Callout（含可折叠）· Obsidian 双链 `[[笔记]]`、`[[笔记|别名]]`、`![[图片.png]]` · Typora `[TOC]`、`==高亮==`、`H~2~O`、`x^2^`、`++插入++` · 定义列表、缩写、Emoji 短码 · 相对路径图片 · 文档内锚点与跨文件链接。

HTML 文件按真实网页渲染（样式、脚本、相对资源都生效），并能提取标题生成大纲。

## 目录结构

```
mac/Sources/   macOS 外壳：Swift（窗口、菜单、文件读取、本地资源协议、文件监听）
mac/build.sh   一键编译打包（--dmg 生成安装镜像）
windows/       Windows 外壳：Go + WebView2（本地回环 HTTP 桥接、文件监听、单实例）
windows/installer/  NSIS 安装包脚本
web/           界面（index.html / app.css / app.js）与离线依赖
web-src/       渲染引擎源码（改了才需要 web-src/build.sh 重新打包）
samples/       功能演示文档
```

## 许可证

[MIT](LICENSE)。内置的第三方库（markdown-it、KaTeX、Mermaid、highlight.js、DOMPurify 等）各自遵循其原有许可证。
