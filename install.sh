#!/usr/bin/env bash
# Build Apt Pick and put it in the app grid, for this user only.
set -euo pipefail
cd "$(dirname "$0")"
need() { echo "Missing: $1" >&2; echo "Install it with: $2" >&2; exit 1; }
command -v go > /dev/null || need "Go" "sudo apt install golang-go"
command -v gcc > /dev/null || need "a C compiler" "sudo apt install build-essential"
command -v pkg-config > /dev/null || need "pkg-config" "sudo apt install pkg-config"
pkg-config --exists gtk+-3.0 webkit2gtk-4.1 || need "GTK and WebKitGTK headers" "sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev"
command -v aptdcon > /dev/null || need "aptdaemon, which checks for updates" "sudo apt install aptdaemon"

echo "Building. The first time takes a few minutes."
go build -trimpath -tags webkit2_41,desktop,production -ldflags "-s -w" -o build/bin/apt-pick-app .
install -Dm755 build/bin/apt-pick-app ~/.local/bin/apt-pick-app
install -Dm644 build/appicon.png ~/.local/share/icons/hicolor/256x256/apps/apt-pick.png
install -d ~/.local/share/applications
cat > ~/.local/share/applications/apt-pick.desktop <<EOF
[Desktop Entry]
Type=Application
Name=Apt Pick
Comment=Choose which updates to install, and uninstall apps
Exec=$HOME/.local/bin/apt-pick-app
Icon=apt-pick
Terminal=false
Categories=System;PackageManager;
Keywords=Update;Upgrade;Uninstall;Remove;apt;Software;
StartupWMClass=apt-pick
EOF
touch ~/.local/share/icons/hicolor
gtk-update-icon-cache -q -f -t ~/.local/share/icons/hicolor 2>/dev/null || true
update-desktop-database ~/.local/share/applications 2>/dev/null || true
echo "Done. Open Apt Pick from your app grid."
