#!/bin/bash
# 重新打包渲染引擎（只有修改 render.js 或升级依赖时才需要；需要 Node.js）
set -euo pipefail
cd "$(dirname "$0")"
npm install --no-audit --no-fund
npx esbuild render.js --bundle --minify --format=iife --global-name=LumarkMD --outfile=../web/md.js --legal-comments=none
N=node_modules
cp $N/katex/dist/katex.min.css ../web/vendor/katex/ && cp $N/katex/dist/fonts/*.woff2 ../web/vendor/katex/fonts/
cp $N/mermaid/dist/mermaid.min.js ../web/vendor/
for t in github github-dark atom-one-light atom-one-dark tokyo-night-light tokyo-night-dark stackoverflow-light stackoverflow-dark xcode vs2015; do cp $N/highlight.js/styles/$t.min.css ../web/vendor/hljs/; done
node make-mock.js
echo "✓ web/md.js 已更新"
