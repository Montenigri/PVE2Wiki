# 🦊 PVE2Wiki

**PVE2Wiki syncs Proxmox VE nodes, VMs, LXCs and storage into Wiki.js pages on a schedule.**

[![CI](https://github.com/Montenigri/PVE2Wiki/actions/workflows/ci.yml/badge.svg)](https://github.com/Montenigri/PVE2Wiki/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Montenigri/PVE2Wiki?display_name=tag)](https://github.com/Montenigri/PVE2Wiki/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/Montenigri/PVE2Wiki)](go.mod)

![PVE2Wiki dashboard](docs/dashboard.png)

PVE2Wiki polls the Proxmox API, renders each resource through a Markdown template, and creates or updates the matching Wiki.js page. Unchanged resources are skipped and removed resources are archived instead of deleted.

---

## ✨ Features

- **Automated documentation** for nodes, VMs, LXCs, storage and physical disks.
- **Change detection** with a hash per entity, so the wiki is only updated when something changed.
- **Web dashboard** for credentials, sync interval and Markdown templates.
- **Single binary**: the Vue dashboard and SQLite database live next to one Go executable.
- **Archive, don't delete**: entities that disappear from Proxmox are moved under `<base>/archive/`.

---

## ✅ Prerequisites

- **Proxmox VE** 7.x, 8.x or 9.x with the REST API v2 enabled (default).
  An API token with the `PVEAuditor` role on `/` is enough.
- **Wiki.js** 2.x with the GraphQL API enabled and an API token that can read and write pages.
- **Build tools** (source build only): Go 1.26+, Node.js 20+ and a C compiler (`build-essential` on Debian/Ubuntu, `gcc` on most Linux distributions). The SQLite driver uses cgo.

---

## 🚀 Quick Start

### Prebuilt binary (Linux)

```bash
curl -fLO https://github.com/Montenigri/PVE2Wiki/releases/latest/download/pve2wiki-linux-amd64
curl -fLO https://github.com/Montenigri/PVE2Wiki/releases/latest/download/checksums.txt
sha256sum -c checksums.txt --ignore-missing && chmod +x pve2wiki-linux-amd64
sudo mv pve2wiki-linux-amd64 /usr/local/bin/pve2wiki
pve2wiki server --port 8080
```

Use `pve2wiki-linux-arm64` on ARM64 hosts. The release workflow publishes both architectures plus `checksums.txt` for every `v*` tag.

### Build from source

```bash
sudo apt install -y build-essential          # Debian/Ubuntu build tools
git clone https://github.com/Montenigri/PVE2Wiki.git && cd PVE2Wiki
(cd web/ui && npm ci && npm run build)      # build the Vue dashboard
CGO_ENABLED=1 go build -trimpath -o pve2wiki ./cmd/pve2wiki
./pve2wiki server --port 8080
```

Open `http://<host>:8080`, go to **Settings**, enter the Proxmox and Wiki.js credentials, save, then click **Scan Now / Init**. The scheduler keeps syncing every 15 minutes by default.

---

## ⚙️ Configuration

Settings are stored in SQLite and edited from the dashboard. Environment variables seed a setting only on first run, when the database has no value for it. `--port` and `--db` override the listen port and database path.

| Environment variable | Setting | Default | Description |
|---|---|---|---|
| `PROXMOX_URL` | `proxmox_url` | — | Proxmox API URL, e.g. `https://10.0.0.10:8006` |
| `PROXMOX_TOKEN_ID` | `proxmox_token_id` | — | Token ID, e.g. `pve2wiki@pve!dashboard` |
| `PROXMOX_SECRET` | `proxmox_secret` | — | Token secret (UUID) |
| `PROXMOX_INSECURE` | `proxmox_insecure` | `false` | Skip TLS verification for self-signed Proxmox certificates |
| `WIKI_URL` | `wiki_url` | — | Wiki.js GraphQL endpoint, e.g. `https://wiki.example.com/graphql` |
| `WIKI_TOKEN` | `wiki_token` | — | Wiki.js API token |
| `BASE_FOLDER` | `base_folder` | `pve2wiki` | Wiki.js path prefix for generated pages |
| `SYNC_INTERVAL` | `sync_interval` | `15` | Minutes between automatic syncs |
| `AUTH_USERNAME` | `auth_username` | — | Optional HTTP Basic Auth user for the dashboard |
| `AUTH_PASSWORD` | `auth_password` | — | Optional HTTP Basic Auth password |
| `PORT` | — | `8080` | HTTP listen port |
| `DB_PATH` | — | `pve2wiki.db` | SQLite database path |

### Proxmox token

1. **Datacenter → Permissions → Users**: create a user such as `pve2wiki@pve`.
2. **Datacenter → Permissions**: assign `PVEAuditor` on `/`.
3. **Datacenter → Permissions → API Tokens**: create a token for that user and uncheck **Privilege Separation**.
4. Copy the token ID (`pve2wiki@pve!dashboard`) and the secret shown once.

### Wiki.js token

1. **Administration → API Access**: create an API key.
2. Grant page read/write permissions and copy the token.
3. Use the GraphQL endpoint (`https://<wiki>/graphql`), not the web page URL.

### Templates

Templates are Go `text/template` strings stored per entity type (`vm`, `lxc`, `node`, `storage`, `disk`, `changelog`). The fields available on every entity are:

| Field | Description |
|---|---|
| `{{.ID}}` | Entity ID, e.g. `vm-100` |
| `{{.Name}}` | Display name |
| `{{.Type}}` | `vm`, `lxc`, `node`, `storage` or `disk` |
| `{{.Status}}` | Current status |
| `{{.Node}}` | Host node |
| `{{.Cores}}` | Allocated CPU cores |
| `{{.MemoryMB}}` | Memory in MB |
| `{{.TotalDisk}}` | Size in bytes (storage and disks) |
| `{{.IPAddress}}` | IP address, content types or disk model |
| `{{.Nodes}}` | Node list or disk vendor |
| `{{.HardwareInfo}}` | Network and PCI details (nodes only) |

Helpers: `{{FormatMB .MemoryMB}}`, `{{FormatBytes .TotalDisk}}`, `{{.ID | EntityHistory}}`, `{{range PCIMainDevices .HardwareInfo.PCI}}` and `{{range PCIOtherDevices .HardwareInfo.PCI}}`. See [docs/TEMPLATES.md](docs/TEMPLATES.md) for examples.

---

## 🖥️ Run as a service

```bash
sudo mkdir -p /opt/pve2wiki
sudo mv pve2wiki /usr/local/bin/pve2wiki
sudo tee /etc/systemd/system/pve2wiki.service >/dev/null <<'EOF'
[Unit]
Description=PVE2Wiki
After=network.target

[Service]
WorkingDirectory=/opt/pve2wiki
ExecStart=/usr/local/bin/pve2wiki server --port 8080
Restart=always

[Install]
WantedBy=multi-user.target
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now pve2wiki
```

The SQLite database is created in the working directory (`/opt/pve2wiki/pve2wiki.db`).

---

## 🛠️ Development

```bash
(cd web/ui && npm ci && npm run dev)   # Vite dev server for the dashboard
go vet ./...
go test ./...
go build ./...
```

The Vite dev server expects the Go API on `localhost:8080`; use `npm run build` to embed the production assets in the binary.

---

## ⚠️ Known limitations

- **VM guest IP addresses are not collected.** The Proxmox `qemu` list does not include guest interfaces, so `{{.IPAddress}}` is `N/A` for VMs. LXC addresses are not fetched either.
- **Wiki.js pages are archived, never deleted.** Removing a page from Wiki.js is a manual operation.
- **Secrets are stored in plaintext** in the local SQLite database; dashboard Basic Auth is also plaintext. Protect the database file and do not expose the dashboard to untrusted networks.
- **One sync at a time.** Automatic and manual syncs are serialized; a second run waits for the first to finish.
- **Permission errors are per resource.** If the Proxmox token lacks access to an endpoint, that resource group is skipped and logged, while the rest of the sync continues.
- **Prebuilt binaries are glibc builds.** They run on Debian/Ubuntu and other glibc distributions; Alpine/musl needs a source build (or `gcompat`).
- `install.sh` is an optional convenience installer for a tagged release; the source build above is the supported path.

---

## 📖 Documentation

- [Architecture & Design](docs/ARCHITECTURE.md)
- [Template Variables Guide](docs/TEMPLATES.md)
- [Plugin Development](docs/PLUGINS.md)
- [Deployment Guide](HOW_TO_DEPLOY.md)
- [Changelog](CHANGELOG.md)

## 🤝 Contributing

Issues and pull requests are welcome. Run `go vet ./...` and `go test ./...` before opening a PR.

## 📄 License

MIT. See [LICENSE](LICENSE).
