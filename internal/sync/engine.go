package sync

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"log"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/user/pve2wiki/internal"
	"github.com/user/pve2wiki/internal/config"
)

type Engine struct {
	DB     *config.DB
	PVE    internal.InfrastructureProvider
	Wiki   internal.WikiProvider
	mu     sync.Mutex
}

func NewEngine(db *config.DB, pve internal.InfrastructureProvider, wiki internal.WikiProvider) *Engine {
	return &Engine{
		DB:   db,
		PVE:  pve,
		Wiki: wiki,
	}
}

// hashEntity creates a SHA256 hash of the entity's fields to detect changes
func hashEntity(e internal.PVEEntity) string {
	data := fmt.Sprintf("%s|%s|%s|%s|%s|%d|%d|%s",
		e.ID, e.Name, e.Type, e.Status, e.Node, e.Cores, e.MemoryMB, e.IPAddress)
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", hash)
}

func (e *Engine) RunSync() error {
	if !e.mu.TryLock() {
		log.Println("Sync already in progress, skipping this run.")
		return fmt.Errorf("sync already in progress")
	}
	defer e.mu.Unlock()

	log.Println("Starting sync cycle...")

	// 1. Fetch base configuration
	baseFolder, err := e.DB.GetSetting("base_folder")
	if err != nil || baseFolder == "" {
		baseFolder = "pve2wiki" // Default
	}
	baseFolder = strings.TrimSuffix(baseFolder, "/")

	// 2. Fetch all entities from Proxmox
	var currentEntities []internal.PVEEntity
	
	nodes, err := e.PVE.GetNodes()
	if err == nil {
		currentEntities = append(currentEntities, nodes...)
	}

	vms, err := e.PVE.GetVMs()
	if err == nil {
		currentEntities = append(currentEntities, vms...)
	}

	lxcs, err := e.PVE.GetLXCs()
	if err == nil {
		currentEntities = append(currentEntities, lxcs...)
	}

	// Fetch previously synced state from DB
	dbStates, err := e.DB.GetAllSyncStates()
	if err != nil {
		return fmt.Errorf("failed to load sync state: %v", err)
	}

	// Create maps for fast lookups
	pveMap := make(map[string]internal.PVEEntity)
	for _, entity := range currentEntities {
		entity.Hash = hashEntity(entity)
		pveMap[entity.ID] = entity
	}

	dbMap := make(map[string]internal.SyncState)
	for _, state := range dbStates {
		dbMap[state.ID] = state
	}

	// 3. Handle Creations and Updates
	for id, pveEntity := range pveMap {
		state, inDB := dbMap[id]

		if !inDB || state.Archived {
			// CREATE (or un-archive)
			log.Printf("Creating wiki page for %s (%s)", pveEntity.Name, pveEntity.ID)
			
			content, err := e.renderTemplate(pveEntity)
			if err != nil {
				log.Printf("Error rendering template for %s: %v", pveEntity.ID, err)
				continue
			}

			wikiPath := fmt.Sprintf("%s/%s/%s", baseFolder, pveEntity.Type, pveEntity.ID)
			title := fmt.Sprintf("[%s] %s", strings.ToUpper(string(pveEntity.Type)), pveEntity.Name)
			
			err = e.Wiki.CreatePage(wikiPath, content, title)
			if err != nil {
				log.Printf("Failed to create wiki page for %s: %v", pveEntity.ID, err)
				continue
			}

			// Save state
			newState := internal.SyncState{
				ID:       id,
				Type:     pveEntity.Type,
				Hash:     pveEntity.Hash,
				WikiPath: wikiPath,
				Archived: false,
			}
			e.DB.UpdateSyncState(&newState)

		} else if state.Hash != pveEntity.Hash {
			// UPDATE
			log.Printf("Updating wiki page for %s (%s) - hash changed", pveEntity.Name, pveEntity.ID)
			
			content, err := e.renderTemplate(pveEntity)
			if err != nil {
				log.Printf("Error rendering template for %s: %v", pveEntity.ID, err)
				continue
			}

			err = e.Wiki.UpdatePage(state.WikiPath, content)
			if err != nil {
				log.Printf("Failed to update wiki page for %s: %v", pveEntity.ID, err)
				continue
			}

			// Update state
			state.Hash = pveEntity.Hash
			e.DB.UpdateSyncState(&state)
		}
	}

	// 4. Handle Deletions (Archiving)
	for id, state := range dbMap {
		_, inPVE := pveMap[id]

		if !inPVE && !state.Archived {
			// DELETED IN PROXMOX -> Move to Archive
			dateSuffix := time.Now().Format("02012006") // ddMMyyyy
			archivePath := fmt.Sprintf("%s/archive/%s/%s-%s", baseFolder, state.Type, id, dateSuffix)

			log.Printf("Archiving wiki page for deleted entity %s to %s", id, archivePath)
			
			err := e.Wiki.MovePage(state.WikiPath, archivePath)
			if err != nil {
				log.Printf("Failed to archive wiki page %s: %v", state.WikiPath, err)
				continue
			}

			// Update state
			state.WikiPath = archivePath
			state.Archived = true
			e.DB.UpdateSyncState(&state)
		}
	}

	log.Println("Sync cycle completed successfully.")
	return nil
}

func (e *Engine) renderTemplate(entity internal.PVEEntity) (string, error) {
	// 1. Get raw template string from DB
	var templateStr string
	err := e.DB.Conn.QueryRow("SELECT content FROM templates WHERE type = ?", string(entity.Type)).Scan(&templateStr)
	
	// Fallback to a hardcoded template if nothing is configured
	if err != nil {
		templateStr = fmt.Sprintf("# {{.Name}}\nStatus: {{.Status}}\nType: %s", entity.Type)
	}

	// 2. Parse and Execute
	tmpl, err := template.New(string(entity.Type)).Parse(templateStr)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	err = tmpl.Execute(&buf, entity)
	if err != nil {
		return "", err
	}

	return buf.String(), nil
}
