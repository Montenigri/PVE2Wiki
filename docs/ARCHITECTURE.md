# 🏛️ Architecture & Design

**PVE2Wiki** is a highly efficient sync engine that bridges the Proxmox REST API with the Wiki.js GraphQL API. It is designed around an embedded Vue frontend and an SQLite database, compiled into a single static Go binary.

## 🗂️ Project Structure

```text
pve2wiki/
├── cmd/
│   └── pve2wiki/         # Main application entry point (CLI commands, HTTP server startup)
├── internal/
│   ├── config/           # SQLite connection, schema migrations, and settings management
│   ├── proxmox/          # Proxmox REST API client (Nodes, VMs, LXCs, Storage polling)
│   ├── wikijs/           # Wiki.js GraphQL client (Page creation, updating, tree management)
│   ├── sync/             # Core synchronization logic (diffing, templating, error handling)
│   └── ui/               # REST API endpoints for the Vue.js configuration dashboard
├── web/
│   └── ui/               # Vue.js / Vite SPA (Single Page Application) source code
├── docs/                 # Documentation (Templates, Architecture, Plugins)
├── go.mod                # Go module definitions
└── README.md
```

## 🔄 Core Synchronization Workflow

The core sync engine (`internal/sync`) runs on an internal ticker (e.g., every `x` minutes) or via manual trigger from the web UI. 

1. **Poll Proxmox Data**: 
   - `internal/proxmox` calls the `nodes/`, `qemu/`, `lxc/`, and `storage/` API endpoints.
   - It builds an internal, normalized struct of the entire infrastructure tree.
2. **Read Templates**: 
   - `internal/config` fetches the user-defined Markdown templates from the SQLite database.
   - Example `VM` template: 
     ```markdown
     # {{.Name}} (VM-{{.VMID}})
     - **Status**: {{.Status}}
     - **OS**: {{.OS}}
     - **CPU Cores**: {{.Cores}}
     - **Memory**: {{.MemoryMB}} MB
     - **Node**: {{.Node}}
     ```
3. **Generate Markdown**:
   - The Go `text/template` engine renders the Proxmox data into the Markdown strings.
4. **Diffing & Wiki.js Push**:
   - `internal/wikijs` issues a GraphQL query to Wiki.js to fetch the current page (e.g., at path `/proxmox/nodes/pve1/vms/100`).
   - If the page does not exist or the rendered Markdown differs from the existing content, a `pagesCreate` or `pagesUpdate` GraphQL mutation is triggered.

## 🌐 Web UI Dashboard

The Vue.js application is built using Vite and then embedded into the Go binary using Go 1.16+ `go:embed`.
- The user accesses the web dashboard via the single port exposed by the Go web server.
- The UI communicates with the Go backend via a JSON REST API (`/api/v1/...`).
- Authentication for the web UI is handled via a simple hashed password stored in the SQLite DB, configured on first boot.

## 🔌 Plugin System (Future Roadmap)

PVE2Wiki is built with a decoupled architecture. The source (`internal/proxmox`) and destination (`internal/wikijs`) are abstracted.

In future releases, we will implement Go interfaces for `Provider` and `Destination`. This will allow the community to build plugins:
- **Destinations**: BookStack, Notion, Confluence, Discord Webhooks.
- **Providers**: VMware vSphere, XCP-ng, TrueNAS.

## 🗄️ Database Schema

The SQLite database (`pve2wiki.db`) contains the following key tables:
- `settings`: Key-value store (Proxmox URL, Tokens, Sync Interval).
- `templates`: Markdown templates for different entity types (Node, VM, LXC, Storage).
- `sync_history`: Logs of recent syncs, errors, and updated pages for the UI dashboard to display.
- `users`: Local UI credentials.
