#!/bin/bash
# Build Lumark.app with the Xcode Command Line Tools only (no Xcode project needed).
#   ./build.sh            → build/Lumark.app  (universal: Apple silicon + Intel)
#   ./build.sh --install  → also copy to /Applications
set -euo pipefail
cd "$(dirname "$0")"

command -v swiftc >/dev/null || { echo "需要先安装命令行工具：xcode-select --install"; exit 1; }

APP="build/Lumark.app"
rm -rf build && mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" build/obj

FLAGS=(-O -whole-module-optimization -framework AppKit -framework WebKit -framework UniformTypeIdentifiers -framework CoreServices)
echo "→ 编译 Swift…"
if swiftc "${FLAGS[@]}" -target arm64-apple-macos12.0 -o build/obj/Lumark-arm64 Sources/*.swift \
   && swiftc "${FLAGS[@]}" -target x86_64-apple-macos12.0 -o build/obj/Lumark-x86_64 Sources/*.swift; then
  lipo -create -output "$APP/Contents/MacOS/Lumark" build/obj/Lumark-arm64 build/obj/Lumark-x86_64
else
  echo "  通用二进制失败，改为仅编译本机架构"
  swiftc "${FLAGS[@]}" -target "$(uname -m)-apple-macos12.0" -o "$APP/Contents/MacOS/Lumark" Sources/*.swift
fi

echo "→ 复制资源…"
cp Info.plist "$APP/Contents/Info.plist"
mkdir -p "$APP/Contents/Resources/web"
(cd ../web && tar --exclude mock.js -cf - .) | (cd "$APP/Contents/Resources/web" && tar -xf -)

echo "→ 生成图标…"
ICONSET=build/obj/AppIcon.iconset
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s icon/AppIcon.png --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) icon/AppIcon.png --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"

echo "→ 本地签名…"
codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || echo "  (签名跳过)"
rm -rf build/obj

du -sh "$APP" | awk '{print "✓ 完成：build/Lumark.app（" $1 "）"}'

if [[ "${1:-}" == "--install" ]]; then
  rm -rf /Applications/Lumark.app && cp -R "$APP" /Applications/
  echo "✓ 已安装到 /Applications/Lumark.app"
fi
