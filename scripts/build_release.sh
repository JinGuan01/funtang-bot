#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/release"
rm -rf "$OUT"
mkdir -p "$OUT"

copy_docs() {
  local dest="$1"
  cp "$ROOT/README.md" "$dest/使用说明-README.md"
  mkdir -p "$dest/docs/images"
  if [ -d "$ROOT/docs/images" ]; then
    cp "$ROOT/docs/images/"*.png "$dest/docs/images/" 2>/dev/null || true
  fi
}

make_mac_bundle() {
  local arch="$1"
  local label="$2"
  local dir="$OUT/$label"
  mkdir -p "$dir"

  echo "Building darwin/$arch -> $label"
  (cd "$ROOT" && CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -ldflags="-s -w" -o "$dir/funtang-bot" .)
  chmod +x "$dir/funtang-bot"

  cat > "$dir/1-首次导入主号.command" <<'EOF'
#!/usr/bin/env bash
cd "$(dirname "$0")"
xattr -dr com.apple.quarantine ./funtang-bot 2>/dev/null || true
./funtang-bot -add master
echo ""
read -n 1 -s -r -p "按任意键关闭窗口..."
EOF

  cat > "$dir/2-导入独立子号(可选).command" <<'EOF'
#!/usr/bin/env bash
cd "$(dirname "$0")"
xattr -dr com.apple.quarantine ./funtang-bot 2>/dev/null || true
./funtang-bot -add member
echo ""
read -n 1 -s -r -p "按任意键关闭窗口..."
EOF

  cat > "$dir/3-启动凌烟阁决.command" <<'EOF'
#!/usr/bin/env bash
cd "$(dirname "$0")"
xattr -dr com.apple.quarantine ./funtang-bot 2>/dev/null || true
./funtang-bot
echo ""
read -n 1 -s -r -p "程序已退出，按任意键关闭窗口..."
EOF

  chmod +x "$dir/"*.command
  copy_docs "$dir"

  cat > "$dir/Mac首次打开提示.txt" <<'EOF'
【Mac 首次运行说明】
1. 首次双击 .command 脚本时，如果系统提示“无法验证开发者”：
   请右键点击该文件 → 选择“打开” → 在弹窗中点击“仍要打开”（仅首次需要一次）。
2. 操作顺序：
   - 第一步：双击「1-首次导入主号.command」导入主号助记词或私钥（仅本地加密保存）。
   - 第二步：双击「3-启动凌烟阁决.command」启动程序，浏览器会自动打开控制面板。
   - 如有其他独立助记词/私钥子号，可双击「2-导入独立子号(可选).command」导入。
3. 详细图文教程请打开「使用说明-README.md」。
EOF

  (cd "$OUT" && zip -q -r "${label}.zip" "$label")
}

make_win_bundle() {
  local arch="$1"
  local label="$2"
  local dir="$OUT/$label"
  mkdir -p "$dir"

  echo "Building windows/$arch -> $label"
  (cd "$ROOT" && CGO_ENABLED=0 GOOS=windows GOARCH="$arch" go build -ldflags="-s -w" -o "$dir/funtang-bot.exe" .)

  printf '@echo off\r\nchcp 65001 >nul\r\ncd /d "%%~dp0"\r\nfuntang-bot.exe -add master\r\necho.\r\npause\r\n' > "$dir/1-首次导入主号.bat"
  printf '@echo off\r\nchcp 65001 >nul\r\ncd /d "%%~dp0"\r\nfuntang-bot.exe -add member\r\necho.\r\npause\r\n' > "$dir/2-导入独立子号(可选).bat"
  printf '@echo off\r\nchcp 65001 >nul\r\ncd /d "%%~dp0"\r\nfuntang-bot.exe\r\necho.\r\npause\r\n' > "$dir/3-启动凌烟阁决.bat"

  copy_docs "$dir"

  printf '【Windows 首次运行说明】\r\n1. 请先完整解压 ZIP 压缩包到独立文件夹（不要直接在压缩包里双击运行）。\r\n2. 第一步：双击「1-首次导入主号.bat」导入主号助记词或私钥（仅本地加密保存）。\r\n3. 第二步：双击「3-启动凌烟阁决.bat」启动程序，浏览器会自动打开控制面板。\r\n4. 如有其他独立助记词/私钥子号，可双击「2-导入独立子号(可选).bat」导入。\r\n5. 详细图文教程请打开「使用说明-README.md」。\r\n' > "$dir/Windows首次打开提示.txt"

  (cd "$OUT" && zip -q -r "${label}.zip" "$label")
}

make_mac_bundle "arm64" "凌烟阁决-Funtang-Mac-Apple芯片"
make_mac_bundle "amd64" "凌烟阁决-Funtang-Mac-Intel芯片"
make_win_bundle "amd64" "凌烟阁决-Funtang-Windows-64位"

ls -lh "$OUT/"*.zip
