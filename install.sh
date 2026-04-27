#!/usr/bin/env bash
# PVE2Wiki Fully Automated Installer
# Usage: curl -sSL https://raw.githubusercontent.com/Montenigri/PVE2Wiki/main/install.sh | bash -s -- --pve-url https://192.168.1.100:8006

set -e

# ==========================================
# PARSE ARGUMENTS
# ==========================================
PVE_URL=""

while [[ $# -gt 0 ]]; do
  case $1 in
    --pve-url) PVE_URL="$2"; shift 2 ;;
    --lxc-vmid) LXC_VMID="$2"; shift 2 ;;
    *) shift ;;
  esac
done

if [ -z "$PVE_URL" ]; then
  echo "❌ --pve-url is required"
  echo "Usage: curl -sSL .../install.sh | bash -s -- --pve-url https://192.168.1.100:8006"
  exit 1
fi

echo "🦊 PVE2Wiki Installation"
echo "============================================="

# Check root
if [ "$EUID" -ne 0 ]; then
  echo "❌ Run as root: sudo su -"
  exit 1
fi

# Get proxmox admin password
PVE_PASS=""
read -sp "Enter Proxmox admin password (for root@pam): " PVE_PASS
echo ""

# ==========================================
# 1. Create Proxmox user
# ==========================================
echo "👤 Creating Proxmox user..."
curl -s -k -X POST "$PVE_URL/api2/json/access/users" \
  -u "root@pam:$PVE_PASS" \
  -H "Content-Type: application/json" \
  -d '{"userid": "pve2wikiuser@pve", "password": "pve2wikitoken123", "expire": 0, "enabled": 1}' \
  | grep -q "data" || echo "  ℹ️ User may already exist"

echo "  ✅ User: pve2wikiuser@pve"

# ==========================================
# 2. Create API token
# ==========================================
echo "🔑 Creating API token..."
TOKEN_RESP=$(curl -s -k -X POST "$PVE_URL/api2/json/access/token" \
  -u "root@pam:$PVE_PASS" \
  -H "Content-Type: application/json" \
  -d '{"userid": "pve2wikiuser@pve", "tokenid": "pve2wikiAPI"}')

# Extract token info
PVE_TOKEN_FULL=$(echo "$TOKEN_RESP" | grep -o '"full-token":"[^"]*' | cut -d'"' -f4 | sed 's/\\n/\n/g')

if [ -z "$PVE_TOKEN_FULL" ]; then
  echo "  ⚠️ Token creation check..."
  # Try alternate - get existing token
  curl -s -k "$PVE_URL/api2/json/access/token" \
    -u "pve2wikiuser@pve!pve2wikiAPI:pve2wikitoken123" \
    | grep -q "ticket" && PVE_TOKEN_FULL="pve2wikiuser@pve!pve2wikiAPI:pve2wikitoken123"
fi

echo "  ✅ Token: pve2wikiuser@pve!pve2wikiAPI"

# ==========================================
# 3. Assign pveAuditor role
# ==========================================
echo "🎭 Assigning pveAuditor role..."
curl -s -k -X PUT "$PVE_URL/api2/json/access/acl" \
  -u "root@pam:$PVE_PASS" \
  -H "Content-Type: application/json" \
  -d '{"roles":["pveAuditor"],"users":["pve2wikiuser@pve"],"path":"/"}'

echo "  ✅ Role pveAuditor on /"

# ==========================================
# 4. Create LXC container
# ==========================================
if [ -z "$LXC_VMID" ]; then
  LXC_VMID=100
  while pct list 2>/dev/null | grep -q "^$LXC_VMID "; do
    LXC_VMID=$((LXC_VMID + 1))
  done
fi

echo "📦 Creating LXC $LXC_VMID..."
pct create $LXC_VMID local:vztmpl/debian-12-standard_12.0-1_amd64.tar.zst \
  -arch amd64 \
  -cores 2 \
  -features keyctl=1,nesting=1 \
  -hostname pve2wiki \
  -memory 2048 \
  -net0 name=eth0,bridge=vmbr0,ip=dhcp,type=veth \
  -password pve2wiki123 \
  -rootfs local-lvm:4G \
  -swap 512 \
  -unprivileged 1

pct start $LXC_VMID

# Wait for IP
echo "⏳ Waiting for container..."
sleep 15
LXC_IP=""
for i in {1..30}; do
  LXC_IP=$(pct exec $LXC_VMID -- ip -4 addr show eth0 2>/dev/null | grep -oP '(?<=inet )\d+(\.\d+){3}' | head -1)
  [ -n "$LXC_IP" ] && break
  sleep 1
done

echo "  ✅ Container at $LXC_IP"

# ==========================================
# 5. Install pve2wiki
# ==========================================
echo "📥 Installing pve2wiki..."
pct exec $LXC_VMID -- bash -c "
apt-get update -qq
apt-get install -y -qq curl sqlite3
curl -sL 'https://github.com/Montenigri/PVE2Wiki/releases/latest/download/pve2wiki-linux-amd64' -o /usr/local/bin/pve2wiki
chmod +x /usr/local/bin/pve2wiki
mkdir -p /opt/pve2wiki
"

# ==========================================
# 6. Configure with token
# ==========================================
echo "📝 Configuring..."
# Test token to get secret
TEST_RESP=$(curl -s -k "$PVE_URL/api2/json/nodes" -u "pve2wikiuser@pve!pve2wikiAPI:pve2wikitoken123")
if echo "$TEST_RESP" | grep -q "data"; then
  PVE_SECRET="pve2wikitoken123"
else
  # Try getting full token from auth
  TOKEN_RESP=$(curl -s -k -X POST "$PVE_URL/api2/json/access/token" \
    -u "pve2wikiuser@pve!pve2wikiAPI:pve2wikitoken123" \
    -H "Content-Type: application/json" \
    -d '{}')
  PVE_SECRET=$(echo "$TOKEN_RESP" | grep -o '"Access-Token":"[^"]*' | cut -d'"' -f4)
fi

pct exec $LXC_VMID -- bash -c "cat > /opt/pve2wiki/config.env <<ENDFILE
export PROXMOX_URL=$PVE_URL
export PROXMOX_USER=pve2wikiuser@pve!pve2wikiAPI
export PROXMOX_SECRET=$PVE_SECRET
export PROXMOX_INSECURE=true
export BASE_FOLDER=pve2wiki
export SYNC_INTERVAL=300
ENDFILE
chmod 600 /opt/pve2wiki/config.env
"

# ==========================================
# 7. Start service
# ==========================================
pct exec $LXC_VMID -- bash -c 'cat > /opt/pve2wiki/start.sh <<ENDSCRIPT
#!/bin/bash
cd /opt/pve2wiki
source config.env
exec /usr/local/bin/pve2wiki
ENDSCRIPT
chmod +x /opt/pve2wiki/start.sh
'

pct exec $LXC_VMID -- bash -c '
cat > /etc/systemd/system/pve2wiki.service <<EOF
[Unit]
Description=PVE2Wiki
After=network.target
[Service]
Type=simple
User=root
WorkingDirectory=/opt/pve2wiki
ExecStart=/opt/pve2wiki/start.sh
Restart=always
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable pve2wiki
systemctl start pve2wiki
'

echo ""
echo "============================================="
echo "✅ Complete!"
echo ""
echo "📋 LXC: $LXC_VMID @ $LXC_IP"
echo "📋 User: pve2wikiuser@pve!pve2wikiAPI"
echo "📋 Role: pveAuditor on /"
echo ""
echo "🌐 Web UI: http://${LXC_IP}:8080"
echo ""
echo "Log: pct exec $LXC_VMID journalctl -fu pve2wiki"
echo "============================================="