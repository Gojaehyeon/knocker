#!/usr/bin/env bash
#
# Build Knocker.app — a single-bundle macOS 13+ menu bar app that embeds the
# Go helper as a LaunchDaemon registered via SMAppService.
#
# Output: ./Knocker.app  (drag into /Applications, then launch)
#
set -euo pipefail
cd "$(dirname "$0")"

APP_NAME="Knocker"
BUNDLE_ID="com.tntlabgo.knocker"
HELPER_LABEL="com.tntlabgo.knocker.helper"
APP_DIR="${APP_NAME}.app"
CONTENTS="${APP_DIR}/Contents"

if ! command -v swiftc >/dev/null; then
  echo "error: swiftc not found." >&2
  echo "  install Xcode Command Line Tools:  xcode-select --install" >&2
  exit 1
fi
if ! command -v go >/dev/null; then
  echo "error: go not found. install from https://go.dev/dl/" >&2
  exit 1
fi

echo "==> cleaning"
rm -rf "${APP_DIR}"
mkdir -p "${CONTENTS}/MacOS" \
         "${CONTENTS}/Resources" \
         "${CONTENTS}/Library/LaunchDaemons"

echo "==> building Go helper (knocker-helper)"
( cd .. && go build -o "app/${CONTENTS}/MacOS/knocker-helper" . )

echo "==> compiling Swift menu bar app"
swiftc \
  -O \
  -target arm64-apple-macos13 \
  -framework Cocoa \
  -framework ServiceManagement \
  -o "${CONTENTS}/MacOS/${APP_NAME}" \
  KnockerApp.swift

echo "==> writing Info.plist"
cat > "${CONTENTS}/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key>          <string>${APP_NAME}</string>
    <key>CFBundleIdentifier</key>          <string>${BUNDLE_ID}</string>
    <key>CFBundleName</key>                <string>${APP_NAME}</string>
    <key>CFBundleDisplayName</key>         <string>Knocker</string>
    <key>CFBundlePackageType</key>         <string>APPL</string>
    <key>CFBundleVersion</key>             <string>0.2</string>
    <key>CFBundleShortVersionString</key>  <string>0.2</string>
    <key>LSMinimumSystemVersion</key>      <string>13.0</string>
    <key>LSUIElement</key>                 <true/>
    <key>NSHighResolutionCapable</key>     <true/>
    <key>NSAppTransportSecurity</key>
    <dict>
        <key>NSAllowsLocalNetworking</key> <true/>
    </dict>
</dict>
</plist>
PLIST

echo "==> writing bundled LaunchDaemon plist"
cat > "${CONTENTS}/Library/LaunchDaemons/${HELPER_LABEL}.plist" <<HPLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>${HELPER_LABEL}</string>

    <key>BundleProgram</key>
    <string>Contents/MacOS/knocker-helper</string>

    <key>ProgramArguments</key>
    <array>
        <string>Contents/MacOS/knocker-helper</string>
        <string>--gui</string>
        <string>--fire</string>
        <string>--gui-addr</string>
        <string>127.0.0.1:8765</string>
    </array>

    <key>RunAtLoad</key>  <true/>
    <key>KeepAlive</key>  <true/>

    <key>StandardOutPath</key>
    <string>/tmp/knocker-helper.log</string>
    <key>StandardErrorPath</key>
    <string>/tmp/knocker-helper.err</string>
</dict>
</plist>
HPLIST

echo "==> ad-hoc code-sign (deep)"
# Sign the inner binaries first, then the bundle as a whole. --deep is
# deprecated but fine for ad-hoc self-use builds.
codesign --force --sign - "${CONTENTS}/MacOS/knocker-helper"
codesign --force --sign - "${CONTENTS}/MacOS/${APP_NAME}"
codesign --force --deep --sign - "${APP_DIR}"

echo ""
echo "✓ built ${APP_DIR}"
ls -lh "${CONTENTS}/MacOS/"
echo ""
cat <<INSTRUCTIONS
install:
  1) drag ${APP_DIR} into /Applications
       cp -R ${APP_DIR} /Applications/
  2) launch it
       open /Applications/${APP_DIR}
  3) click the menu bar ◇ icon → 'enable helper…'
  4) macOS will either start it immediately or ask you to approve in
     System Settings → General → Login Items & Extensions
     (the app has an 'Open System Settings' button in the dialog)
  5) the icon turns into ◆ when the daemon is running
INSTRUCTIONS
