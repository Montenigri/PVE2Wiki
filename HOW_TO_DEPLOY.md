# 🚀 How to Deploy PVE2Wiki

This guide provides step-by-step instructions for deploying PVE2Wiki and configuring it for the first time. Because PVE2Wiki is compiled into a single, self-contained Go binary (with the Vue.js frontend embedded inside), deployment is incredibly simple and requires zero dependencies!

---

## 🛠️ Deployment: Proxmox LXC (Recommended)

Running PVE2Wiki inside an unprivileged Linux Container (LXC) on your Proxmox host is the most efficient and recommended method.

### 1. Create the LXC
Create a lightweight container (Alpine Linux or Debian/Ubuntu work great) in your Proxmox web interface. Assign it minimal resources (e.g., 1 Core, 256MB RAM, 2GB Disk).

### 2. Download and Install
Log into your newly created LXC console and download the binary. *(Note: If you are building from source, simply upload the compiled `pve2wiki` binary to the container).*

```bash
# Example for downloading a pre-compiled release (when available)
# wget https://github.com/yourusername/PVE2Wiki/releases/latest/download/pve2wiki-linux-amd64
# chmod +x pve2wiki-linux-amd64
# mv pve2wiki-linux-amd64 /usr/local/bin/pve2wiki

# If you compiled it yourself, just move the binary to your bin folder:
chmod +x pve2wiki
mv pve2wiki /usr/local/bin/
```

### 3. Create a Systemd Service (Autostart)
To ensure PVE2Wiki runs in the background and starts automatically on boot, create a systemd service.

```bash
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
```

Create the working directory, reload systemd, and start the service:

```bash
mkdir -p /opt/pve2wiki
systemctl daemon-reload
systemctl enable --now pve2wiki
```

PVE2Wiki is now running on port `8080`!

---

## ⚙️ Initial Configuration

Now that the software is running, navigate to `http://<your-lxc-ip>:8080` in your web browser. 

### Step 1: Proxmox API Credentials
You need an API Token so PVE2Wiki can read your infrastructure data.

1. Log into your **Proxmox VE** web interface.
2. Go to **Datacenter** -> **Permissions** -> **Users** and create a new user (e.g., `pve2wiki@pve`).
3. Go to **Datacenter** -> **Permissions** and assign the new user the `PVEAuditor` role on the `/` (root) path. *(This ensures read-only access).*
4. Go to **Datacenter** -> **Permissions** -> **API Tokens**.
5. Create a new token for your `pve2wiki@pve` user. Uncheck "Privilege Separation" so it inherits the `PVEAuditor` role.
6. **Copy the Token ID and Secret**.

In the PVE2Wiki Web Dashboard under the **Settings** tab:
* **API URL**: `https://<proxmox-ip>:8006`
* **Token ID**: E.g., `pve2wiki@pve!mytoken`
* **Secret**: Paste the generated UUID.
* **Disable TLS Verification**: Check this box if your Proxmox server uses a default self-signed certificate.

### Step 2: Wiki.js Credentials
You need a GraphQL token to allow PVE2Wiki to create and update wiki pages.

1. Log into your **Wiki.js** instance as an Administrator.
2. Go to **Administration** -> **API Access**.
3. Create a new API Key.
4. Set the **Expiration** to a distant future date (or never).
5. Grant the token full `read`, `write`, and `manage` permissions for Pages.
6. **Copy the Token**.

In the PVE2Wiki Web Dashboard under the **Settings** tab:
* **GraphQL Endpoint**: `https://<your-wiki-domain>/graphql`
* **Personal Access Token**: Paste the token here.
* **Base Folder**: Enter the root folder path where you want pages created (e.g., `infrastructure/proxmox`).

### Step 3: Secure Your Dashboard
By default, the PVE2Wiki dashboard is open to anyone on your network. 
In the **Settings** tab under **Security**, enter a **Web Dashboard Username** and **Password**. 
Once saved, you will immediately be required to log in to access the interface.

### Step 4: Templates & First Sync
1. Navigate to the **Templates** tab. Here you can customize exactly how a VM, LXC, Node, or Storage Drive page will look in Wiki.js using standard Markdown.
2. Once you are happy with the templates, navigate to the **Dashboard** tab.
3. Click the **"Scan Now / Init"** button.

PVE2Wiki will immediately reach out to Proxmox, fetch all your nodes, VMs, and LXCs, and push beautifully formatted Markdown pages straight to your Wiki.js instance! The background scheduler will now automatically keep them up to date based on your configured sync interval.
