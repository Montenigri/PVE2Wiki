#!/usr/bin/env bash
source <(curl -s https://raw.githubusercontent.com/tteck/Proxmox/main/misc/build.func)
# Copyright (c) 2021-2024 tteck
# Author: tteck (tteckster)
# License: MIT
# https://github.com/tteck/Proxmox/raw/main/LICENSE

function header_info {
clear
cat <<"EOF"
    ____ _    __ ______ ___ _       ___ __  _ 
   / __ \ |  / // ____//__ \ |     / (_) /_(_)
  / /_/ / | / // __/   __/ / | /| / / / //_/ / 
 / ____/| |/ // /___  / __/| |/ |/ / / ,< / /  
/_/     |___//_____/ /____/|__/|__/_/_/|_/_/   
                                               
EOF
}
header_info
echo -e "Loading..."
APP="PVE2Wiki"
var_disk="2"
var_cpu="1"
var_ram="512"
var_os="debian"
var_version="12"
variables
color
catch_errors

function default_settings() {
  CT_TYPE="1"
  PW=""
  CT_ID=$NEXTID
  HN=$RN
  DISK_SIZE="$var_disk"
  CORE_COUNT="$var_cpu"
  RAM_SIZE="$var_ram"
  BRG="vmbr0"
  NET="dhcp"
  GATE=""
  APT_CACHER=""
  APT_CACHER_IP=""
  DISABLEIP6="no"
  MTU=""
  SD=""
  NS=""
  MAC=""
  VLAN=""
  SSH="no"
  VERB="no"
  ECHO_MESSAGE=""
}

function update_script() {
header_info
if [[ ! -f /usr/local/bin/pve2wiki ]]; then msg_error "No ${APP} Installation Found!"; exit; fi
msg_info "Updating $APP"
systemctl stop pve2wiki

# Make sure you change YOUR_USERNAME to your actual GitHub username!
DOWNLOAD_URL=$(curl -s https://api.github.com/repos/YOUR_USERNAME/PVE2Wiki/releases/latest | grep "browser_download_url.*pve2wiki-linux-amd64" | cut -d '"' -f 4)
if [ -z "$DOWNLOAD_URL" ]; then
  msg_error "Could not find a valid release binary to update to."
  exit 1
fi
wget -qO /usr/local/bin/pve2wiki "$DOWNLOAD_URL"
chmod +x /usr/local/bin/pve2wiki

systemctl start pve2wiki
msg_ok "Updated $APP Successfully!"
exit
}

start
build_container
description

msg_ok "Completed Successfully!\n"
echo -e "${APP} should be reachable by going to the following URL.
         ${BL}http://${IP}:8080${CL} \n"
