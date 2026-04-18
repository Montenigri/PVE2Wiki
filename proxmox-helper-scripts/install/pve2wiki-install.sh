#!/usr/bin/env bash

# Copyright (c) 2021-2024 tteck
# Author: tteck (tteckster)
# License: MIT
# https://github.com/tteck/Proxmox/raw/main/LICENSE

source /dev/stdin <<< "$FUNCTIONS_FILE_PATH"
color
verb_ip6
catch_errors
setting_up_container
network_check
update_os

msg_info "Installing Dependencies"
$STD apt-get install -y curl sudo mc sqlite3 wget ca-certificates
msg_ok "Installed Dependencies"

msg_info "Installing PVE2Wiki"
GITHUB_REPO="Montenigri/PVE2Wiki"
LATEST_RELEASE_URL="https://api.github.com/repos/${GITHUB_REPO}/releases/latest"

DOWNLOAD_URL=$(curl -s $LATEST_RELEASE_URL | grep "browser_download_url.*pve2wiki-linux-amd64" | cut -d '"' -f 4)

if [ -z "$DOWNLOAD_URL" ]; then
  msg_error "Could not find a binary release for $GITHUB_REPO. Ensure you have created a GitHub Release and attached 'pve2wiki-linux-amd64'."
  exit 1
fi

wget -qO /usr/local/bin/pve2wiki "$DOWNLOAD_URL"
chmod +x /usr/local/bin/pve2wiki
mkdir -p /opt/pve2wiki
msg_ok "Installed PVE2Wiki"

msg_info "Creating Service"
cat <<EOF >/etc/systemd/system/pve2wiki.service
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
systemctl enable -q --now pve2wiki.service
msg_ok "Created Service"

motd_ssh
customize

msg_info "Cleaning up"
$STD apt-get -y autoremove
$STD apt-get -y autoclean
msg_ok "Cleaned"
