#!/bin/bash
# Build Lumark.app with the Xcode Command Line Tools only (no Xcode project needed).
#   ./build.sh            → build/Lumark.app  (universal: Apple silicon macOS 12+, Intel macOS 13+)
#   ./build.sh --install  → also copy to /Applications
#   ./build.sh --dmg      → also make build/Lumark-<version>-macOS.dmg
set -euo pipefail
cd "$(dirname "$0")"

command -v swiftc >/dev/null || { echo "需要先安装命令行工具：xcode-select --install"; exit 1; }

VERSION="$(tr -d '[:space:]' < ../VERSION)"
APP="build/Lumark.app"
rm -rf build && mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" build/obj

FLAGS=(-O -whole-module-optimization -framework AppKit -framework WebKit -framework UniformTypeIdentifiers -framework CoreServices)
echo "→ 编译 Swift…"
# The Intel slice targets macOS 13: the Command Line Tools no longer ship the x86_64 back-deployment libraries for 12.
if swiftc "${FLAGS[@]}" -target arm64-apple-macos12.0 -o build/obj/Lumark-arm64 Sources/*.swift \
   && swiftc "${FLAGS[@]}" -target x86_64-apple-macos13.0 -o build/obj/Lumark-x86_64 Sources/*.swift; then
  lipo -create -output "$APP/Contents/MacOS/Lumark" build/obj/Lumark-arm64 build/obj/Lumark-x86_64
else
  echo "  通用二进制失败，改为仅编译本机架构"
  swiftc "${FLAGS[@]}" -target "$(uname -m)-apple-macos12.0" -o "$APP/Contents/MacOS/Lumark" Sources/*.swift
fi

echo "→ 复制资源…"
cp Info.plist "$APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $VERSION" "$APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $VERSION" "$APP/Contents/Info.plist"
mkdir -p "$APP/Contents/Resources/web"
(cd ../web && tar --exclude mock.js -cf - .) | (cd "$APP/Contents/Resources/web" && tar -xf -)

echo "→ 生成图标…"
# <name>-small.png is a bolder drawing for 32 px and below.
icon_src() { [ "$2" -le 32 ] && echo "icon/$1-small.png" || echo "icon/$1.png"; }
for name in AppIcon AppIconDark; do   # AppIconDark: optional icon, chosen in Settings
  ICONSET="build/obj/$name.iconset"
  mkdir -p "$ICONSET"
  for s in 16 32 128 256 512; do
    sips -z $s $s "$(icon_src $name $s)" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
    sips -z $((s*2)) $((s*2)) "$(icon_src $name $((s*2)))" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/$name.icns"
done

echo "→ 本地签名…"
codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || echo "  (签名跳过)"
rm -rf build/obj

du -sh "$APP" | awk -v a="$(lipo -archs "$APP/Contents/MacOS/Lumark")" '{print "✓ 完成：build/Lumark.app（" $1 "，" a "）"}'

for arg in "$@"; do
  case "$arg" in
    --install)
      rm -rf /Applications/Lumark.app && cp -R "$APP" /Applications/
      echo "✓ 已安装到 /Applications/Lumark.app" ;;
    --dmg)
      echo "→ 制作 DMG…"
      DMG="build/Lumark-$VERSION-macOS.dmg"
      STAGE=build/dmg
      rm -rf "$STAGE" && mkdir -p "$STAGE"
      cp -R "$APP" "$STAGE/"
      ln -s /Applications "$STAGE/Applications"
      hdiutil create -quiet -volname "Lumark $VERSION" -srcfolder "$STAGE" -fs HFS+ -format UDZO -imagekey zlib-level=9 -ov "$DMG"
      rm -rf "$STAGE"
      hdiutil verify -quiet "$DMG"
      ls -lh "$DMG" | awk '{print "✓ " $9 "（" $5 "）"}' ;;
  esac
done
