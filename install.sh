#!/usr/bin/env bash
set -euo pipefail

# knocker installer — builds, installs binary + default config, prompts for launchd.
# run from the repo root: ./install.sh

cd "$(dirname "$0")"

if ! command -v go >/dev/null; then
  echo "error: go not found in PATH. install from https://go.dev/dl/" >&2
  exit 1
fi

echo "==> building knocker"
go mod tidy
go build -o knocker .

echo "==> installing binary to /usr/local/bin"
sudo install -m 0755 knocker /usr/local/bin/knocker

CONFIG_DIR="${HOME}/.config/knocker"
CONFIG_FILE="${CONFIG_DIR}/config.yaml"
if [[ ! -f "${CONFIG_FILE}" ]]; then
  mkdir -p "${CONFIG_DIR}"
  cp config.example.yaml "${CONFIG_FILE}"
  echo "==> wrote default config at ${CONFIG_FILE}"
else
  echo "==> keeping existing config at ${CONFIG_FILE}"
fi

cat <<EOF

✓ installed.

next steps:
  1) calibrate:     sudo knocker --calibrate
  2) run:           sudo knocker -v
  3) auto-start:    sudo cp com.user.knocker.plist /Library/LaunchDaemons/
                    sudo launchctl load /Library/LaunchDaemons/com.user.knocker.plist
EOF
