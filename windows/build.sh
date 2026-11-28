#!/bin/bash
# Build Lumark for Windows (x64) and its installer — runs on macOS, Linux or Git Bash on Windows.
#   ./build.sh            → dist/Lumark.exe + dist/Lumark-<version>-Windows-x64-Setup.exe
#   ./build.sh --exe-only → skip the installer
# Needs: Go and NSIS (makensis).
set -euo pipefail
cd "$(dirname "$0")"

VERSION="$(tr -d '[:space:]' < ../VERSION)"
DIST=dist
mkdir -p "$DIST" build

echo "→ 同步界面文件（../web → webroot）"
rsync -a --delete --exclude mock.js --exclude .gitkeep ../web/ webroot/ 2>/dev/null || {
  # rsync is missing on Git Bash: fall back to a plain copy
  find webroot -mindepth 1 ! -name .gitkeep -exec rm -rf {} + ; cp -R ../web/. webroot/ ; rm -f webroot/mock.js ; }

echo "→ 版本信息与图标（winres/icon.png、winres/Lumark.ico 由 mac/icon/AppIcon.png 生成）"
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64 --product-version "$VERSION.0" --file-version "$VERSION.0" --out rsrc

echo "→ 编译 Lumark.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -H windowsgui -X main.version=$VERSION" -o "$DIST/Lumark.exe" .
ls -lh "$DIST/Lumark.exe" | awk '{print "  " $5 "  " $9}'

[[ "${1:-}" == "--exe-only" ]] && exit 0

echo "→ 制作安装包"
cp winres/Lumark.ico build/Lumark.ico
cp "$DIST/Lumark.exe" build/Lumark.exe
cp ../LICENSE build/LICENSE.txt
OUT="$DIST/Lumark-$VERSION-Windows-x64-Setup.exe"
HERE="$(pwd -W 2>/dev/null || pwd)"   # Windows-style path under Git Bash
LC_ALL=en_US.UTF-8 makensis -V2 -INPUTCHARSET UTF8 -DVERSION="$VERSION" -DSRCDIR="$HERE/build" -DOUTFILE="$HERE/$OUT" installer/lumark.nsi
ls -lh "$OUT" | awk '{print "✓ " $9 "（" $5 "）"}'
