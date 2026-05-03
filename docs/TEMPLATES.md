# Template Guide

PVE2Wiki uses Go's `text/template` package to generate Markdown pages from Proxmox data. Templates are stored in SQLite and can be customized via the web UI.

## Template Types

| Type | Description | Default Path |
|------|-----------|------------|
| `vm` | Virtual Machines (QEMU/KVM) | `<base>/vm/vm-<vmid>` |
| `lxc` | Linux Containers | `<base>/lxc/lxc-<vmid>` |
| `node` | Cluster Nodes | `<base>/node/<nodename>` |
| `storage` | Storage Volumes | `<base>/storage/<storage>-<node>` |
| `disk` | Physical Disks | `<base>/disk/<device>-<node>` |
| `changelog` | Change History Page | `<base>/changelog` |

## Available Fields

All fields are accessed via the `{{.FieldName}}` syntax. The template receives a `PVEEntity` struct.

### Core Fields

| Field | Type | Description | Example |
|-------|------|-------------|---------|
| `{{.ID}}` | string | Unique entity ID | `vm-100`, `pve1`, `storage-local-pve1` |
| `{{.Name}}` | string | Display name | `web-server`, `nginx-stack` |
| `{{.Type}}` | string | Entity type | `vm`, `lxc`, `node`, `storage`, `disk` |
| `{{.Status}}` | string | Current status | `running`, `stopped`, `online`, `offline` |
| `{{.Node}}` | string | Host node name | `pve1`, `pve2` |
| `{{.Cores}}` | int | CPU cores allocated | `4` |
| `{{.MemoryMB}}` | int | Memory in MB | `8192` |
| `{{.TotalDisk}}` | int64 | Total disk space in bytes | `107374182400` |
| `{{.IPAddress}}` | string | IP address or content types | `10.0.0.100`, `images,rootdir` |
| `{{.Nodes}}` | string | Comma-separated nodes (storage) | `pve1,pve2,pve3` |
| `{{.Hash}}` | string | Entity hash for change detection | `a1b2c3d4...` |

### Hardware Info (Nodes Only)

For node templates, `HardwareInfo` contains detailed hardware data:

```
{{if .HardwareInfo}}
## Networks
{{range .HardwareInfo.Networks}}
- **{{.Name}}**: {{.Address}} ({{.Type}})
{{end}}

## PCI Devices
{{range .HardwareInfo.PCI}}
- **{{.DeviceName}}**: {{.VendorName}} ({{.Class}})
{{end}}
{{end}}
```

| Field | Type | Description |
|------|------|------------|
| `{{.HardwareInfo.Networks}}` | []NetworkInfo |
| `{{.HardwareInfo.PCI}}` | []PCIInfo |

### NetworkInfo Fields

| Field | Type | Description |
|-------|------|-------------|
| `{{.Name}}` | string | Interface name (e.g., `vmbr0`) |
| `{{.Type}}` | string | Network type |
| `{{.Status}}` | string | Link status |
| `{{.Address}}` | string | IP address |
| `{{.MAC}}` | string | MAC address |
| `{{.MTU}}` | int | MTU value |
| `{{.Active}}` | bool | Whether active |

### PCIInfo Fields

| Field | Type | Description |
|-------|------|-------------|
| `{{.ID}}` | string | PCI ID |
| `{{.Vendor}}` | string | Vendor hex code |
| `{{.VendorName}}` | string | Vendor name |
| `{{.Device}}` | string | Device hex code |
| `{{.DeviceName}}` | string | Device name |
| `{{.Class}}` | string | Device class |
| `{{.IOMMUGroup}}` | int | IOMMU group number |

## Built-in Functions

PVE2Wiki provides several template functions:

### FormatSize / FormatBytes

Converts bytes to human-readable format:

```
{{FormatBytes .TotalDisk}}  → "100.00 GB"
{{FormatMB .MemoryMB}}     → "8.00 GB"
```

### PCIMainDevices

Filters PCI devices that have a name (GPUs, network cards):

```
{{range PCIMainDevices .HardwareInfo.PCI}}
#### {{.DeviceName}}
- Vendor: {{.VendorName}}
{{end}}
```

### PCIOtherDevices

Filters unnamed PCI devices:

```
{{range PCIOtherDevices .HardwareInfo.PCI}}
#### {{.VendorName}}
{{end}}
```

### EntityHistory

Retrieves change history for an entity (returns formatted string):

```
{{.ID | EntityHistory}}
```

### Changelog Fields (Changelog Template Only)

For the `changelog` template type:

| Field | Type | Description |
|-------|------|-------------|
| `{{.Timestamp}}` | string | Change timestamp |
| `{{.Action}}` | string | Action: `created`, `updated`, `deleted` |
| `{{.EntityType}}` | string | Entity type |
| `{{.EntityName}}` | string | Entity name |
| `{{.Details}}` | string | Change details |

## Template Examples

### Basic VM Template

```markdown
# {{.Name}} (VM-{{.ID}})

**Status:** {{.Status}}
**Node:** {{.Node}}
**Cores:** {{.Cores}}
**RAM:** {{FormatMB .MemoryMB}}
**IP:** {{.IPAddress}}

## Change History
{{.ID | EntityHistory}}
```

### Detailed Node Template

```markdown
# {{.Name}}

**Status:** {{.Status}}
**Total RAM:** {{FormatMB .MemoryMB}}

## Hardware

{{if .HardwareInfo}}
### Network Interfaces
{{range .HardwareInfo.Networks}}
| {{.Name}} | {{.Address}} | {{.MAC}} | {{.MTU}} | {{.Status}} |
{{end}}

### GPU & Main PCI Devices
{{range PCIMainDevices .HardwareInfo.PCI}}
- **{{.DeviceName}}** ({{.Class}})
  - Vendor: {{.VendorName}}
  - IOMMU Group: {{.IOMMUGroup}}
{{end}}

### Other Devices
{{range PCIOtherDevices .HardwareInfo.PCI}}
- {{.VendorName}} ({{.Class}})
{{end}}
{{end}}

## Change History
{{.ID | EntityHistory}}
```

### Storage Template

```markdown
# {{.Name}}

**Status:** {{.Status}}
**Node:** {{.Node}}
**Type:** {{.IPAddress}}
**Total:** {{FormatBytes .TotalDisk}}

**Available Content:** {{.Nodes}}

## Change History
{{.ID | EntityHistory}}
```

### Disk Template (with SMART)

```markdown
# {{.Name}}

**Status:** {{.Status}}
**Node:** {{.Node}}
**Size:** {{FormatBytes .TotalDisk}}
**Model:** {{.IPAddress}}
**Vendor:** {{.Nodes}}

## Change History
{{.ID | EntityHistory}}
```

### Changelog Template

```markdown
# Changelog

Recent changes from PVE2Wiki.

| Date | Action | Type | Name | Details |
|------|--------|------|------|--------|
{{range .Entries}}| {{.Timestamp}} | {{.Action}} | {{.EntityType}} | {{.EntityName}} | {{.Details}} |
{{end}}

---
_Last updated: {{.Timestamp}}_
```

### Advanced: Conditional Status Indicators

```markdown
# {{.Name}}

{{if eq .Status "running"}}
**🟢 Running**
{{else if eq .Status "stopped"}}
**🔴 Stopped**
{{else}}
**🟡 {{.Status}}**
{{end}}

## Resources
- CPU: {{.Cores}} cores
- RAM: {{FormatMB .MemoryMB}}
- Disk: {{FormatBytes .TotalDisk}}
```

### Advanced: Resource Comparison with History

```markdown
# {{.Name}} ({{.Type}})

**Current Status:** {{.Status}}

## Current Configuration
- Node: {{.Node}}
- CPU: {{.Cores}} cores
- RAM: {{FormatMB .MemoryMB}}

## Historical Changes
{{.ID | EntityHistory}}
```

## Debugging Templates

Use the preview endpoint to test templates without making wiki changes:

```bash
curl -X POST http://localhost:8080/api/templates/preview \
  -H "Content-Type: application/json" \
  -d '{
    "template": "# {{.Name}}\nStatus: {{.Status}}",
    "entity": {
      "id": "vm-100",
      "name": "test-vm",
      "type": "vm",
      "status": "running",
      "cores": 4,
      "memorymb": 8192
    }
  }'
```

## Best Practices

1. **Always include change history** - Users can track when changes occurred
2. **Use format functions** - `FormatMB` and `FormatBytes` handle edge cases better than manual formatting
3. **Check for nil HardwareInfo** - Use `{{if .HardwareInfo}}...{{end}}` for node templates
4. **Keep templates simple** - Complex templates are harder to maintain
5. **Use conditional status** - Show clear visual indicators for state