#!/usr/bin/env bash
# PVE2Wiki Automatic Installer Script
# Usage: curl -sSL https://raw.githubusercontent.com/Montenigri/PVE2Wiki/main/install.sh | bash

set -e

# ==========================================
# CONFIGURATION
# ** IMPORTANT: Update this variable with your actual GitHub username/repo! **
GITHUB_REPO="Montenigri/PVE2Wiki"
# ==========================================

echo "🦊 Starting PVE2Wiki Installation..."

# 1. Check if running as root
if [ "$EUID" -ne 0 ]; then
  echo "❌ Please run this script as root (use sudo su -)"
  exit 1
fi

# 2. Check for required tools (curl or wget)
if ! command -v curl &> /dev/null && ! command -v wget &> /dev/null; then
  echo "📦 Installing curl/wget..."
  apt-get update && apt-get install -y curl wget || apk add curl wget || yum install -y curl wget
fi

# 3. Download the latest binary release
# We query the GitHub API to find the latest tag and download the asset
LATEST_RELEASE_URL="https://api.github.com/repos/${GITHUB_REPO}/releases/latest"
echo "⬇️ Fetching latest release from $GITHUB_REPO..."

# Get the download URL for the binary (assuming we named it pve2wiki-linux-amd64 in GitHub Actions)
DOWNLOAD_URL=$(curl -s $LATEST_RELEASE_URL | grep "browser_download_url.*pve2wiki-linux-amd64" | cut -d '"' -f 4)

if [ -z "$DOWNLOAD_URL" ]; then
  echo "❌ Error: Could not find a binary release for $GITHUB_REPO."
  echo "Ensure you have created a GitHub Release and attached 'pve2wiki-linux-amd64'."
  exit 1
fi

echo "⬇️ Downloading PVE2Wiki from $DOWNLOAD_URL..."
if command -v curl &> /dev/null; then
  curl -LL -o /usr/local/bin/pve2wiki "$DOWNLOAD_URL"
else
  wget -O /usr/local/bin/pve2wiki "$DOWNLOAD_URL"
fi

chmod +x /usr/local/bin/pve2wiki

# 4. Create the working directory
echo "📁 Setting up working directory at /opt/pve2wiki..."
mkdir -p /opt/pve2wiki

# 5. Create Systemd Service
if command -v systemctl &> /dev/null; then
  echo "⚙️ Creating systemd service..."
  cat <<EOF > /etc/systemd/system/pve2wiki.service
[Unit]
Description=PVE2Wiki Sync Engine
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/pve2wiki
ExecStart=/usr/local/bin/pve2wiki
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

  # 6. Enable and Start
  echo "🚀 Starting PVE2Wiki service..."
  systemctl daemon-reload
  systemctl enable pve2wiki
  systemctl restart pve2wiki
else
  echo "⚠️ Systemd not found. You will need to start /usr/local/bin/pve2wiki manually or use your init system."
fi

# 7. Get IP Address to show the user
IP_ADDR=$(hostname -I | awk '{print $1}')
if [ -z "$IP_ADDR" ]; then
  IP_ADDR="localhost"
fi

echo "============================================="
echo "✅ PVE2Wiki Installation Complete!"
echo ""
echo "🦊 Access your web dashboard at:"
echo "👉 http://${IP_ADDR}:8080"
echo ""
echo "To view logs: journalctl -fu pve2wiki"
echo "============================================="
