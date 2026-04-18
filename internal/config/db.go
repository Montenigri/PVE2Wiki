package config

import (
	"database/sql"
	_ "github.com/mattn/go-sqlite3"
	"github.com/user/pve2wiki/internal"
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
			archived BOOLEAN DEFAULT 0
		);`,
	}

	for _, q := range queries {
		if _, err := db.Conn.Exec(q); err != nil {
			return err
		}
	}

	// Insert default templates if not exist
	db.InsertDefaultTemplates()

	return nil
}

func (db *DB) InsertDefaultTemplates() {
	defaultVM := "# {{.Name}}\n**Status:** {{.Status}}\n**IP:** {{.IPAddress}}\n**Cores:** {{.Cores}}\n**RAM:** {{.MemoryMB}} MB"
	defaultLXC := "# {{.Name}}\n**Status:** {{.Status}}\n**IP:** {{.IPAddress}}\n**Cores:** {{.Cores}}\n**RAM:** {{.MemoryMB}} MB"
	defaultNode := "# {{.Name}}\n**Status:** {{.Status}}"
	
	db.SaveTemplate("vm", defaultVM)
	db.SaveTemplate("lxc", defaultLXC)
	db.SaveTemplate("node", defaultNode)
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
	err := db.Conn.QueryRow("SELECT id, type, hash, wiki_path, archived FROM sync_state WHERE id = ?", id).
		Scan(&s.ID, &s.Type, &s.Hash, &s.WikiPath, &s.Archived)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &s, err
}

func (db *DB) UpdateSyncState(state *internal.SyncState) error {
	_, err := db.Conn.Exec("INSERT INTO sync_state (id, type, hash, wiki_path, archived) VALUES (?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET hash=excluded.hash, wiki_path=excluded.wiki_path, archived=excluded.archived",
		state.ID, state.Type, state.Hash, state.WikiPath, state.Archived)
	return err
}

func (db *DB) GetAllSyncStates() ([]internal.SyncState, error) {
	rows, err := db.Conn.Query("SELECT id, type, hash, wiki_path, archived FROM sync_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var states []internal.SyncState
	for rows.Next() {
		var s internal.SyncState
		if err := rows.Scan(&s.ID, &s.Type, &s.Hash, &s.WikiPath, &s.Archived); err != nil {
			return nil, err
		}
		states = append(states, s)
	}
	return states, nil
}
