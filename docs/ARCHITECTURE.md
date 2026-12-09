# Architecture & Design

## System Overview

PVE2Wiki is a bidirectional sync engine that bridges Proxmox Virtual Environment with Wiki.js. It operates as a daemon that periodically polls Proxmox and generates Markdown documentation in Wiki.js based on customizable templates.

### Core Design Principles

1. **Idempotent Sync** - Running sync multiple times produces the same result (content only updates when data changes)
2. **Provider Abstraction** - Infrastructure and destination layers are swappable interfaces
3. **Template-Driven** - Output format is controlled by Go text/templates stored in SQLite
4. **Self-Contained** - Single binary with embedded SQLite and Vue.js frontend

## Project Structure

```
pve2wiki/
├── cmd/pve2wiki/           # Application entry point
│   └── main.go            # CLI, HTTP server, routing
├── internal/
│   ├── config/           # Database management
│   │   └── db.go        # SQLite schema, migrations, queries
│   ├── proxmox/         # Proxmox API client
│   │   └── client.go   # REST API wrapper
│   ├── wikijs/          # Wiki.js API client
│   │   └── client.go   # GraphQL client
│   ├── sync/            # Core sync engine
│   │   ├── engine.go   # Main sync logic
│   │   └── scheduler.go # Background scheduling
│   └── interfaces.go    # Core interfaces/types
├── cmd/pve2wiki/
│   └── main.go          # CLI, HTTP server, REST API handlers
├── web/
│   ├── embed.go        # Embedded assets (go:embed)
│   └── ui/          # Vue.js SPA source
│       ├── src/      # Vue components
│       ├── dist/     # Built assets
│       └── package.json
└── docs/             # Documentation
    ├── ARCHITECTURE.md
    ├── TEMPLATES.md
    └── PLUGINS.md
```

## Component Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                     HTTP Server (Echo)                      │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐    │
│  │   UI API   │  │  Sync API  │  │ Config API │    │
│  └─────────────┘  └─────────────┘  └─────────────┘    │
└──────────────────────────┬────────────────────────────────┘
                           │
              ┌────────────┼────────────┐
              │            │            │
     ┌────────▼────┐ ┌────▼────┐ ┌──▼─────┐
     │   Config   │ │  Sync   │ │  PVE   │
     │    (DB)   │ │ Engine │ │  API   │
     └────────────┘ └────────┘ │ Client │
                              └────────┘
                                     │
                                     ▼
                              ┌──────────────┐
                              │  Proxmox   │
                              │    API    │
                              └──────────┘
```

## Core Components

### 1. Configuration Database (`internal/config/db.go`)

SQLite database managing:
- Settings (API credentials, sync intervals)
- Templates (Markdown templates per entity type)
- Sync State (tracked entities and their hashes)
- History (storage, health, changelog)

### 2. Proxmox Client (`internal/proxmox/client.go`)

Wraps the Proxmox REST API v2:
- Node discovery and hardware info
- VM/LXC listing with configs
- Storage and content types
- Disk listing with SMART status
- Ceph cluster health
- Cluster quorum status

### 3. Wiki.js Client (`internal/wikijs/client.go`)

GraphQL client for:
- Page creation with Markdown editor
- Page updates
- Page moves (for archiving)
- Page deletion

### 4. Sync Engine (`internal/sync/engine.go`)

Core synchronization logic:
- Fetches entities from Proxmox
- Renders templates to Markdown
- Computes entity hashes for change detection
- Creates/updates/moves pages in Wiki.js
- Maintains sync state in SQLite

### 5. Scheduler (`internal/sync/scheduler.go`)

Background job runner:
- Configurable sync interval
- Manual trigger support
- Error recovery

## Data Flow

### Sync Cycle

```
1. Poll Proxmox API
   ├─ GetNodes()
   ├─ GetVMs()
   ├─ GetLXCs()
   ├─ GetStorage()
   ├─ GetDisks()
   └─ GetClusterStatus()
   
2. Normalize to PVEEntity[]
   ├─ Compute hash: SHA256(ID|Name|Status|...)
   └─ Store in memory map

3. Load existing sync state from SQLite
   └─ Compare hashes

4. For each entity with new/changed hash:
   ├─ Load template from DB
   ├─ Render with text/template
   ├─ Create/Update Wiki.js page
   └─ Update sync_state table

5. Archive deleted entities
   └─ Move to archive path

6. Update changelog
   └─ Render changelog template
```

## Database Schema

### Tables

```sql
-- Key-value settings
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT
);

-- Markdown templates per entity type
CREATE TABLE templates (
    type TEXT PRIMARY KEY,
    content TEXT
);

-- Tracked sync state
CREATE TABLE sync_state (
    id TEXT PRIMARY KEY,
    type TEXT,
    hash TEXT,
    wiki_path TEXT,
    archived BOOLEAN DEFAULT 0,
    entity_data TEXT
);

-- Storage usage history
CREATE TABLE storage_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    node TEXT,
    storage_name TEXT,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    total_bytes INTEGER,
    used_bytes INTEGER,
    content_types TEXT
);

-- Health tracking (Ceph, SMART)
CREATE TABLE health_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    component TEXT,
    item_id TEXT,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    status TEXT,
    details TEXT
);

-- Change log
CREATE TABLE changelog (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    action TEXT,
    entity_type TEXT,
    entity_id TEXT,
    entity_name TEXT,
    details TEXT
);
```

## Entity Mapping

Proxmox API entities map to internal types:

| Proxmox Endpoint | Entity Type | Example ID |
|------------------|------------|------------|
| `/nodes` | node | `pve1` |
| `/nodes/{node}/qemu` | vm | `vm-100` |
| `/nodes/{node}/lxc` | lxc | `lxc-101` |
| `/nodes/{node}/storage` | storage | `storage-local-pve1` |
| `/nodes/{node}/disks/list` | disk | `disk-/dev/sda-pve1` |
| `/cluster/status` | node | `node-pve1` |
| `/cluster/ceph/status` | node | `ceph-cluster` |

## API Integrations

### Proxmox REST API v2

Authentication via API token:
```
Authorization: PVEAPIToken=USER@REALM!TOKENID=SECRET
```

Key endpoints:
- `GET /api2/json/nodes` - Node list
- `GET /api2/json/nodes/{node}/qemu` - VM list
- `GET /api2/json/nodes/{node}/lxc` - LXC list
- `GET /api2/json/nodes/{node}/storage` - Storage list
- `GET /api2/json/nodes/{node}/network` - Network interfaces
- `GET /api2/json/nodes/{node}/hardware/pci` - PCI devices
- `GET /api2/json/nodes/{node}/disks/list` - Physical disks
- `GET /api2/json/cluster/status` - Cluster status
- `GET /api2/json/cluster/ceph/status` - Ceph health

### Wiki.js GraphQL API

Authentication via Bearer token:
```
Authorization: Bearer <token>
```

Mutations (via `/graphql`):
- `pagesCreate` - Create new page
- `pagesUpdate` - Update existing page
- `pagesMove` - Move page to new path
- `pagesDelete` - Delete page

Queries:
- `pages { list }` - List all pages (for path lookup)

## Security

### Authentication Options

1. **Proxmox API Token** - Generated in Proxmox web UI
   - Requires PVEAuditor or higher role

2. **Wiki.js Token** - Personal access token
   - Requires write access to target folder

3. **Web UI Auth** - Optional Basic Auth
   - Stored as plaintext password (not hashed in current version)
   - Enable via `auth_username` and `auth_password` settings

### Network Security

- TLS support for Proxmox connections (`proxmox_insecure` setting)
- Wiki.js typically uses HTTPS

### Recommendations

- Run PVE2Wiki in isolated network segment
- Use API tokens with minimal required permissions
- Do not expose web UI publicly without auth enabled
- Consider running inside LXC container

## Template Rendering

Used Go's `text/template` package with custom functions:

```go
template.FuncMap{
    "FormatSize":      FormatBytes,
    "FormatMB":       FormatMB,
    "EntityHistory":  EntityHistory,
    "PCIMainDevices": PCIMainDevices,
    "PCIOtherDevices": PCIOtherDevices,
}
```

See [TEMPLATES.md](TEMPLATES.md) for full documentation.

## Plugin Architecture

See [PLUGINS.md](PLUGINS.md) for creating new providers and destinations.

Current support:
- **Infrastructure**: Proxmox
- **Destination**: Wiki.js

Planned support:
- **Infrastructure**: VMware vSphere, XCP-ng, TrueNAS
- **Destination**: BookStack, Notion, Confluence, Discord

## Configuration

### Environment Variables

All settings configurable via environment:

| Variable | Description |
|----------|-------------|
| `PROXMOX_URL` | Proxmox API URL |
| `PROXMOX_TOKEN_ID` | API token ID |
| `PROXMOX_SECRET` | API token secret |
| `PROXMOX_INSECURE` | Skip TLS verification |
| `WIKI_URL` | Wiki.js GraphQL endpoint |
| `WIKI_TOKEN` | Wiki.js access token |
| `BASE_FOLDER` | Wiki path prefix |
| `SYNC_INTERVAL` | Sync interval in minutes |
| `AUTH_USERNAME` | Web UI username |
| `AUTH_PASSWORD` | Web UI password |

## Dependencies

### Production

- `github.com/labstack/echo/v4` - HTTP framework
- `github.com/mattn/go-sqlite3` - SQLite driver

### Development

- `github.com/vuejs/core` - Vue.js framework
- `vite` - Build tool

## Performance Considerations

- Single sync runs with mutex lock (prevents parallel syncs)
- Template rendering is CPU-bound
- Network calls are sequential per entity type
- SQLite operations are batched where possible
- Memory footprint: ~50MB baseline

## Error Handling

- Network errors logged but sync continues
- Individual entity failures don't block others
- Failed entities are retried on next sync
- Detailed error logging to both console and in-memory buffer

## Extension Points

1. **Custom Providers** - Implement `InfrastructureProvider` interface
2. **Custom Destinations** - Implement `WikiProvider` interface
3. **Template Functions** - Add to `template.FuncMap` in engine
4. **API Endpoints** - Add routes in `main.go`

## Contributing

See [TEMPLATES.md](TEMPLATES.md) and [PLUGINS.md](PLUGINS.md) for detailed guides.

Key areas for contribution:
- New infrastructure providers
- New wiki destinations
- Template improvements
- UI enhancements