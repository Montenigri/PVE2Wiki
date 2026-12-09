package config

import (
	"database/sql"
	_ "github.com/mattn/go-sqlite3"
	"github.com/Montenigri/pve2wiki/internal"
)

type DB struct {
	Conn *sql.DB
}

func InitDB(path string) (*DB, error) {
	conn, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}

	db := &DB{Conn: conn}
	if err := db.migrate(); err != nil {
		return nil, err
	}

	return db, nil
}

func (db *DB) migrate() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS templates (
			type TEXT PRIMARY KEY,
			content TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS sync_state (
			id TEXT PRIMARY KEY,
			type TEXT,
			hash TEXT,
			wiki_path TEXT,
			archived BOOLEAN DEFAULT 0,
			entity_data TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS storage_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			node TEXT,
			storage_name TEXT,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			total_bytes INTEGER,
			used_bytes INTEGER,
			content_types TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS health_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			component TEXT,
			item_id TEXT,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			status TEXT,
			details TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS changelog (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			action TEXT,
			entity_type TEXT,
			entity_id TEXT,
			entity_name TEXT,
			details TEXT
		);`,
	}

	for _, q := range queries {
		if _, err := db.Conn.Exec(q); err != nil {
			return err
		}
	}

	// Handle existing db: add entity_data column if missing
	if _, err := db.Conn.Exec("SELECT entity_data FROM sync_state LIMIT 1"); err != nil {
		db.Conn.Exec("ALTER TABLE sync_state ADD COLUMN entity_data TEXT")
	}

	// Insert default templates if not exist
	db.InsertDefaultTemplates()

	return nil
}

func (db *DB) InsertDefaultTemplates() {
	defaultVM := "# {{.Name}}\n**Status:** {{.Status}}\n**IP:** {{.IPAddress}}\n**Cores:** {{.Cores}}\n**RAM:** {{FormatMB .MemoryMB}}\n\n## Change History\n{{.ID | EntityHistory}}"
	defaultLXC := "# {{.Name}}\n**Status:** {{.Status}}\n**IP:** {{.IPAddress}}\n**Cores:** {{.Cores}}\n**RAM:** {{FormatMB .MemoryMB}}\n\n## Change History\n{{.ID | EntityHistory}}"
	defaultNode := `# {{.Name}}
**Status:** {{.Status}}
**RAM:** {{FormatMB .MemoryMB}}

## Hardware

{{if .HardwareInfo}}{{range .HardwareInfo.Networks}}
### Network: {{.Name}}
- **Type:** {{.Type}}
- **Status:** {{.Status}}
- **MAC:** {{.MAC}}
- **Address:** {{.Address}}
- **MTU:** {{.MTU}}
{{end}}

### Main PCI Devices
{{range PCIMainDevices .HardwareInfo.PCI}}
#### {{.DeviceName}}
- **Vendor:** {{.VendorName}}
- **Device:** {{.DeviceName}}
- **Class:** {{.Class}}
- **IOMMU Group:** {{.IOMMUGroup}}
{{end}}

### Other Devices
{{range PCIOtherDevices .HardwareInfo.PCI}}
#### {{.VendorName}}
- **Vendor:** {{.VendorName}}
- **Class:** {{.Class}}
- **IOMMU Group:** {{.IOMMUGroup}}
{{end}}{{end}}

## Change History
{{.ID | EntityHistory}}`
	defaultStorage := "# {{.Name}}\n**Status:** {{.Status}}\n**Type:** {{.IPAddress}}\n**Total:** {{FormatBytes .TotalDisk}}\n**Node:** {{.Node}}\n**Content:** {{.Nodes}}\n\n## Change History\n{{.ID | EntityHistory}}"
	defaultDisk := "# {{.Name}}\n**Status:** {{.Status}}\n**Node:** {{.Node}}\n**Size:** {{FormatBytes .TotalDisk}}\n**Model:** {{.IPAddress}}\n**Vendor:** {{.Nodes}}\n\n## Change History\n{{.ID | EntityHistory}}"
	defaultChangelog := "# Changelog\n\n| Date | Action | Type | Name | Details |\n|------|--------|------|------|--------|\n{{range .Entries}}| {{.Timestamp}} | {{.Action}} | {{.EntityType}} | {{.EntityName}} | {{.Details}} |\n{{end}}"

	db.SaveTemplate("vm", defaultVM)
	db.SaveTemplate("lxc", defaultLXC)
	db.SaveTemplate("node", defaultNode)
	db.SaveTemplate("storage", defaultStorage)
	db.SaveTemplate("disk", defaultDisk)
	db.SaveTemplate("changelog", defaultChangelog)
}

func (db *DB) SaveTemplate(entityType, content string) error {
	_, err := db.Conn.Exec("INSERT INTO templates (type, content) VALUES (?, ?) ON CONFLICT(type) DO UPDATE SET content=excluded.content", entityType, content)
	return err
}

func (db *DB) SaveSetting(key, value string) error {
	_, err := db.Conn.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

func (db *DB) GetTemplate(entityType string) (string, error) {
	var content string
	err := db.Conn.QueryRow("SELECT content FROM templates WHERE type = ?", entityType).Scan(&content)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return content, err
}

func (db *DB) GetSetting(key string) (string, error) {
	var val string
	err := db.Conn.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", nil // default empty
	}
	return val, err
}

func (db *DB) GetSyncState(id string) (*internal.SyncState, error) {
	var s internal.SyncState
	err := db.Conn.QueryRow("SELECT id, type, hash, wiki_path, archived, entity_data FROM sync_state WHERE id = ?", id).
		Scan(&s.ID, &s.Type, &s.Hash, &s.WikiPath, &s.Archived, &s.EntityData)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &s, err
}

func (db *DB) UpdateSyncState(state *internal.SyncState) error {
	_, err := db.Conn.Exec("INSERT INTO sync_state (id, type, hash, wiki_path, archived, entity_data) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET hash=excluded.hash, wiki_path=excluded.wiki_path, archived=excluded.archived, entity_data=excluded.entity_data",
		state.ID, state.Type, state.Hash, state.WikiPath, state.Archived, state.EntityData)
	return err
}

func (db *DB) GetAllSyncStates() ([]internal.SyncState, error) {
	rows, err := db.Conn.Query("SELECT id, type, hash, wiki_path, archived, entity_data FROM sync_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var states []internal.SyncState
	for rows.Next() {
		var s internal.SyncState
		if err := rows.Scan(&s.ID, &s.Type, &s.Hash, &s.WikiPath, &s.Archived, &s.EntityData); err != nil {
			return nil, err
		}
		states = append(states, s)
	}
	return states, nil
}

// SaveStorageHistory saves storage statistics to history table
func (db *DB) SaveStorageHistory(node, storageName string, totalBytes, usedBytes int64, contentTypes string) error {
	_, err := db.Conn.Exec(
		"INSERT INTO storage_history (node, storage_name, total_bytes, used_bytes, content_types) VALUES (?, ?, ?, ?, ?)",
		node, storageName, totalBytes, usedBytes, contentTypes,
	)
	return err
}

// SaveHealthHistory saves health status to history table
func (db *DB) SaveHealthHistory(component, itemID, status string, details string) error {
	_, err := db.Conn.Exec(
		"INSERT INTO health_history (component, item_id, status, details) VALUES (?, ?, ?, ?)",
		component, itemID, status, details,
	)
	return err
}

// ChangelogEntry represents a changelog entry
type ChangelogEntry struct {
	ID         int
	Timestamp  string
	Action     string
	EntityType string
	EntityID   string
	EntityName string
	Details    string
}

// SaveChangelog saves a changelog entry
func (db *DB) SaveChangelog(action, entityType, entityID, entityName, details string) error {
	_, err := db.Conn.Exec(
		"INSERT INTO changelog (action, entity_type, entity_id, entity_name, details) VALUES (?, ?, ?, ?, ?)",
		action, entityType, entityID, entityName, details,
	)
	return err
}

// GetChangelog retrieves changelog entries
func (db *DB) GetChangelog(limit int) ([]ChangelogEntry, error) {
	rows, err := db.Conn.Query(
		"SELECT id, timestamp, action, entity_type, entity_id, entity_name, details FROM changelog ORDER BY timestamp DESC LIMIT ?",
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []ChangelogEntry
	for rows.Next() {
		var e ChangelogEntry
		if err := rows.Scan(&e.ID, &e.Timestamp, &e.Action, &e.EntityType, &e.EntityID, &e.EntityName, &e.Details); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// GetEntityChanges retrieves changelog entries for a specific entity
func (db *DB) GetEntityChanges(entityID string, limit int) ([]ChangelogEntry, error) {
	rows, err := db.Conn.Query(
		"SELECT id, timestamp, action, entity_type, entity_id, entity_name, details FROM changelog WHERE entity_id = ? ORDER BY timestamp DESC LIMIT ?",
		entityID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []ChangelogEntry
	for rows.Next() {
		var e ChangelogEntry
		if err := rows.Scan(&e.ID, &e.Timestamp, &e.Action, &e.EntityType, &e.EntityID, &e.EntityName, &e.Details); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// GetEntityByID retrieves entity snapshot from PVE (cached hash data)
func (db *DB) GetEntityByID(id string) (string, string, string, error) {
	var idOut, entityType, entityData string
	err := db.Conn.QueryRow("SELECT id, type, entity_data FROM sync_state WHERE id = ?", id).Scan(&idOut, &entityType, &entityData)
	if err != nil {
		return "", "", "", err
	}
	return idOut, entityType, entityData, nil
}

// GetStorageHistory retrieves storage history for a specific storage
func (db *DB) GetStorageHistory(node, storageName string, limit int) ([]internal.StorageHistory, error) {
	rows, err := db.Conn.Query(
		"SELECT node, storage_name, timestamp, total_bytes, used_bytes, content_types FROM storage_history WHERE node = ? AND storage_name = ? ORDER BY timestamp DESC LIMIT ?",
		node, storageName, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []internal.StorageHistory
	for rows.Next() {
		var h internal.StorageHistory
		if err := rows.Scan(&h.Node, &h.StorageName, &h.Timestamp, &h.TotalBytes, &h.UsedBytes, &h.ContentTypes); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	return history, nil
}

// GetHealthHistory retrieves health history for a specific component/item
func (db *DB) GetHealthHistory(component, itemID string, limit int) ([]internal.HealthHistory, error) {
	rows, err := db.Conn.Query(
		"SELECT component, item_id, timestamp, status, details FROM health_history WHERE component = ? AND item_id = ? ORDER BY timestamp DESC LIMIT ?",
		component, itemID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []internal.HealthHistory
	for rows.Next() {
		var h internal.HealthHistory
		if err := rows.Scan(&h.Component, &h.ItemID, &h.Timestamp, &h.Status, &h.Details); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	return history, nil
}
