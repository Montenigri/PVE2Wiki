# 🦊 PVE2Wiki (Proxmox to Wiki.js Synchronizer)

**PVE2Wiki** is a lightweight, open-source tool designed to automatically document your Proxmox Virtual Environment (PVE) infrastructure into [Wiki.js](https://js.wiki/). It runs completely autonomously, periodically syncing the state of your clusters, nodes, VMs, LXCs, and storage into beautifully formatted wiki pages.

Built with **Go** and **Vue.js**, PVE2Wiki is extremely fast, resource-efficient, and easy to run directly inside a Proxmox LXC container.

---

## ✨ Features

- **Automated Documentation**: Continuously polls your Proxmox VE (standalone or cluster) and updates Wiki.js pages based on real-time data.
- **Entity Coverage**: Automatically maps and creates pages for:
  - 🖥️ **Nodes**: Hardware stats, uptime, versions.
  - 📦 **Virtual Machines (VMs)**: CPU, RAM, Network Interfaces, Disks, OS.
  - 🐳 **Linux Containers (LXCs)**: Resource limits, mount points, IP addresses.
  - 💾 **Storage**: Datastores, usage metrics, content types.
- **Web UI Management**: A built-in, simple Vue.js dashboard to manage:
  - Proxmox API keys and authentication.
  - Wiki.js GraphQL endpoint and tokens.
  - Sync intervals (e.g., every 5 minutes, hourly).
  - Page templates (Customize exactly how your wiki pages look using Markdown templates).
- **SQLite Storage**: Zero-configuration embedded database for storing all settings securely.
- **Plugin Architecture (Coming Soon)**: Extend functionality to post to other platforms (e.g., BookStack, Notion, Discord webhooks).

---

## 🚀 Quick Start (Proxmox LXC)

PVE2Wiki is designed to run perfectly inside an unprivileged Alpine or Debian/Ubuntu LXC container on your Proxmox host.

### 1. Install Dependencies
If running on Debian/Ubuntu inside an LXC:
```bash
apt update && apt install -y wget curl sqlite3
```

### 2. Download the Latest Release
```bash
wget https://github.com/yourusername/PVE2Wiki/releases/latest/download/pve2wiki-linux-amd64
chmod +x pve2wiki-linux-amd64
mv pve2wiki-linux-amd64 /usr/local/bin/pve2wiki
```

### 3. Run the App
```bash
pve2wiki server --port 8080
```
Then navigate to `http://<lxc-ip>:8080` to access the setup UI.

---

## ⚙️ Configuration (Web UI)

Upon first launch, visit the web interface to configure the synchronization:

1. **Proxmox Credentials**: Enter your PVE API URL (e.g., `https://10.0.0.1:8006`), API Token ID, and Secret.
2. **Wiki.js Settings**: Enter your Wiki.js GraphQL Endpoint (e.g., `https://wiki.domain.com/graphql`), your Personal Access Token, and the base path for documentation (e.g., `/infrastructure/proxmox`).
3. **Templates**: You can define custom Markdown templates for how a Node, VM, LXC, or Storage page is generated. Variables like `{{.Name}}`, `{{.Cores}}`, `{{.Memory}}`, and `{{.IPAddress}}` are available.

---

## 🛠️ Tech Stack

- **Backend Logic & Web Server**: Go (Golang) - Provides a single compiled binary with a tiny memory footprint.
- **Web Dashboard**: Vue.js + Vite - A fast, reactive interface embedded directly into the Go binary.
- **Database**: SQLite - Stores the API keys, configuration paths, and custom templates.
- **APIs**:
  - Proxmox VE REST API
  - Wiki.js GraphQL API

## 📖 Documentation

For detailed architecture diagrams, contribution guidelines, and template examples, please see the `docs/` folder:

- [Architecture & Design](docs/ARCHITECTURE.md)
- [Template Variables Guide](docs/TEMPLATES.md)
- [Plugin Development](docs/PLUGINS.md)

## 🤝 Contributing

We welcome contributions! Whether it's adding a new wiki provider plugin, improving the Vue.js UI, or writing better Markdown templates, feel free to open a PR. Please read `CONTRIBUTING.md` first.

## 📄 License

MIT License. See `LICENSE` for more details.
