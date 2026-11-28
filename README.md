# Lumark · 轻量 Markdown / HTML 阅读器（macOS）

![version](https://img.shields.io/badge/version-0.0.1-D97757) ![platform](https://img.shields.io/badge/macOS-12%2B-lightgrey) ![license](https://img.shields.io/badge/license-MIT-blue)

界面参考 Claude 桌面端：两栏布局（左侧目录、右侧阅读区），除红绿灯外只有 4 个按钮。

| 位置 | 按钮 | 快捷键 |
| --- | --- | --- |
| 右上 | 明亮 / 暗夜切换 | ⇧⌘L |
| 右上 | 沉浸全屏（Esc 退出） | ⌃⌘F |
| 右下 | 源码 / 渲染切换 | ⌘/ |
| 左下 | 设置 | ⌘, |

顶部是标签页：每打开一个文件就多一个标签，⌘W 关闭标签页，⇧⌘] / ⇧⌘[ 或 ⌃Tab 切换，⌘1–⌘9 直接跳转，中键点击也能关闭。下次启动会恢复上次的标签页。

其它操作：⌘O 打开文件或文件夹（也可拖进窗口、或在访达里“打开方式 → Lumark”），⌘R 重新载入，⌘\ 隐藏侧栏，⇧⌘O 隐藏大纲，⌘+ / ⌘- / ⌘0 调字号，⌘P 打印或导出 PDF。左侧目录里右键文件可在访达中显示。

## 下载

到 [Releases](https://github.com/peter804762649-ux/Lumark/releases) 下载 `Lumark-0.0.1.zip`，解压后拖进“应用程序”。首次打开如果提示“无法验证开发者”，在访达里右键 Lumark.app → 打开 即可（本地自签名，未做公证）。

## 从源码编译

只需要 Xcode 命令行工具（不需要完整 Xcode）：

```bash
xcode-select --install     # 第一次才需要
cd mac
bash build.sh              # 生成 mac/build/Lumark.app
bash build.sh --install    # 同时安装到 /Applications
```

首次打开如果提示“无法验证开发者”，在访达里右键 Lumark.app → 打开 即可（本地自签名，未做公证）。

## 技术选型

- **原生 Swift + 系统 WKWebView**：不打包浏览器内核（对比 Electron 约 150 MB），App 体积约 7–8 MB，其中 Mermaid 占 5.7 MB 且只在文档含图表时才加载。
- 渲染引擎：markdown-it（CommonMark + GFM）+ KaTeX + Mermaid + highlight.js + DOMPurify，全部离线内置。

## Markdown 兼容性

GFM 表格、任务列表、删除线、自动链接 · 脚注 · YAML Front Matter（以属性表显示）· `$行内$` / `$$块级$$` / ```math 公式 · Mermaid · 代码高亮（190+ 语言）· 内嵌 HTML（details、kbd、对齐、iframe 视频等）· GitHub 提示块 `> [!NOTE]` 与 Obsidian Callout（含可折叠）· Obsidian 双链 `[[笔记]]`、`[[笔记|别名]]`、`![[图片.png]]` · Typora `[TOC]`、`==高亮==`、`H~2~O`、`x^2^`、`++插入++` · 定义列表、缩写、Emoji 短码 · 相对路径图片 · 文档内锚点与跨文件链接。

HTML 文件按真实网页渲染（样式、脚本、相对资源都生效），并能提取标题生成大纲。

## 目录结构

```
mac/Sources/   Swift 原生外壳（窗口、菜单、文件读取、本地资源协议、文件监听）
mac/build.sh   一键编译打包
web/           界面（index.html / app.css / app.js）与离线依赖
web-src/       渲染引擎源码（改了才需要 web-src/build.sh 重新打包）
samples/       功能演示文档
```

## 许可证

[MIT](LICENSE)。内置的第三方库（markdown-it、KaTeX、Mermaid、highlight.js、DOMPurify 等）各自遵循其原有许可证。
