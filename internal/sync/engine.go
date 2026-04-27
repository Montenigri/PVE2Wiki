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
	"github.com/user/pve2wiki/internal/proxmox"
)

type Engine struct {
	DB     *config.DB
	PVE    internal.InfrastructureProvider
	Wiki   internal.WikiProvider
	mu     sync.Mutex
	logger func(format string, args ...interface{})
}

func NewEngine(db *config.DB, pve internal.InfrastructureProvider, wiki internal.WikiProvider, logger func(format string, args ...interface{})) *Engine {
	return &Engine{
		DB:     db,
		PVE:    pve,
		Wiki:   wiki,
		logger: logger,
	}
}

func hashEntity(e internal.PVEEntity) string {
	data := fmt.Sprintf("%s|%s|%s|%s|%s|%d|%d|%s",
		e.ID, e.Name, e.Type, e.Status, e.Node, e.Cores, e.MemoryMB, e.IPAddress)
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", hash)
}

func (e *Engine) log(format string, args ...interface{}) {
	if e.logger != nil {
		e.logger(format, args...)
	} else {
		log.Printf(format, args...)
	}
}

func (e *Engine) RunSync() error {
	if !e.mu.TryLock() {
		e.log("Sync already in progress, skipping this run.")
		return fmt.Errorf("sync already in progress")
	}
	defer e.mu.Unlock()

	e.log("Starting sync cycle...")

	baseFolder, err := e.DB.GetSetting("base_folder")
	if err != nil || baseFolder == "" {
		baseFolder = "pve2wiki"
	}
	baseFolder = strings.TrimSuffix(baseFolder, "/")

	if pveWithCallbacks, ok := e.PVE.(*proxmox.ProxmoxClient); ok {
		pveWithCallbacks.SetStorageHistoryCallback(func(h *internal.StorageHistory) {
			e.DB.SaveStorageHistory(h.Node, h.StorageName, h.TotalBytes, h.UsedBytes, h.ContentTypes)
		})
		pveWithCallbacks.SetHealthHistoryCallback(func(h *internal.HealthHistory) {
			e.DB.SaveHealthHistory(h.Component, h.ItemID, h.Status, h.Details)
		})
	}

	var currentEntities []internal.PVEEntity

	e.log("Fetching nodes from Proxmox...")
	nodes, err := e.PVE.GetNodes()
	if err != nil {
		e.log("Error fetching nodes: %v", err)
	} else {
		e.log("Fetched %d nodes", len(nodes))
		for _, node := range nodes {
			e.log("  Node: %s (%s) - %d MB RAM", node.ID, node.Name, node.MemoryMB)
		}
		currentEntities = append(currentEntities, nodes...)
	}

	e.log("Fetching cluster status...")
	clusterStatus, err := e.PVE.GetClusterStatus()
	if err != nil {
		e.log("Error fetching cluster status: %v", err)
	} else {
		e.log("Fetched %d cluster status entities", len(clusterStatus))
		currentEntities = append(currentEntities, clusterStatus...)
	}

	e.log("Fetching Ceph health...")
	cephHealth, err := e.PVE.GetCephHealth()
	if err != nil {
		e.log("Error fetching Ceph health: %v", err)
	} else if cephHealth != nil {
		e.log("Fetched Ceph health: %s", cephHealth.Status)
		currentEntities = append(currentEntities, *cephHealth)
	}

	vms, err := e.PVE.GetVMs()
	if err != nil {
		e.log("Error fetching VMs: %v", err)
	} else {
		e.log("Fetched %d VMs", len(vms))
		currentEntities = append(currentEntities, vms...)
	}

	lxcs, err := e.PVE.GetLXCs()
	if err != nil {
		e.log("Error fetching LXCs: %v", err)
	} else {
		e.log("Fetched %d LXCs", len(lxcs))
		currentEntities = append(currentEntities, lxcs...)
	}

	e.log("Fetching sync state from database...")
	dbStates, err := e.DB.GetAllSyncStates()
	if err != nil {
		return fmt.Errorf("failed to load sync state: %v", err)
	}
	e.log("Loaded %d sync states from database", len(dbStates))

	e.log("Fetching storage from Proxmox...")
	storage, err := e.PVE.GetStorage()
	if err != nil {
		e.log("Error fetching storage: %v", err)
	} else {
		e.log("Fetched %d storage entities", len(storage))
		currentEntities = append(currentEntities, storage...)
	}

	e.log("Fetching disk information...")
	disks, err := e.PVE.GetDisks()
	if err != nil {
		e.log("Error fetching disks: %v", err)
	} else {
		e.log("Fetched %d disk entities", len(disks))
		currentEntities = append(currentEntities, disks...)
	}

	pveMap := make(map[string]internal.PVEEntity)
	for _, entity := range currentEntities {
		entity.Hash = hashEntity(entity)
		pveMap[entity.ID] = entity
	}

	dbMap := make(map[string]internal.SyncState)
	for _, state := range dbStates {
		dbMap[state.ID] = state
	}

	e.log("Processing %d entities for creation/update", len(pveMap))
	createdCount := 0
	updatedCount := 0
	skippedCount := 0

	for id, pveEntity := range pveMap {
		state, inDB := dbMap[id]

		if !inDB || state.Archived {
			e.log("Creating wiki page for %s (%s) [%s]", pveEntity.Name, pveEntity.ID, pveEntity.Type)

			content, err := e.RenderTemplate(pveEntity)
			if err != nil {
				e.log("Error rendering template for %s: %v", pveEntity.ID, err)
				skippedCount++
				continue
			}

			wikiPath := fmt.Sprintf("%s/%s/%s", baseFolder, pveEntity.Type, pveEntity.ID)
			title := fmt.Sprintf("[%s] %s", strings.ToUpper(string(pveEntity.Type)), pveEntity.Name)

			err = e.Wiki.CreatePage(wikiPath, content, title)
			if err != nil {
				e.log("Failed to create wiki page for %s: %v", pveEntity.ID, err)
				skippedCount++
				continue
			}

			newState := internal.SyncState{
				ID:       id,
				Type:     pveEntity.Type,
				Hash:     pveEntity.Hash,
				WikiPath: wikiPath,
				Archived: false,
			}
			e.DB.UpdateSyncState(&newState)
			createdCount++
			e.log("Successfully created wiki page for %s", pveEntity.ID)
		} else if state.Hash != pveEntity.Hash {
			e.log("Updating wiki page for %s (%s) - hash changed", pveEntity.Name, pveEntity.ID)

			content, err := e.RenderTemplate(pveEntity)
			if err != nil {
				e.log("Error rendering template for %s: %v", pveEntity.ID, err)
				skippedCount++
				continue
			}

			err = e.Wiki.UpdatePage(state.WikiPath, content)
			if err != nil {
				e.log("Failed to update wiki page for %s: %v", pveEntity.ID, err)
				skippedCount++
				continue
			}

			state.Hash = pveEntity.Hash
			e.DB.UpdateSyncState(&state)
			updatedCount++
			e.log("Successfully updated wiki page for %s", pveEntity.ID)
		} else {
			skippedCount++
		}
	}
	e.log("Sync summary: %d created, %d updated, %d skipped (no change)", createdCount, updatedCount, skippedCount)

	for id, state := range dbMap {
		_, inPVE := pveMap[id]

		if !inPVE && !state.Archived {
			dateSuffix := time.Now().Format("02012006")
			archivePath := fmt.Sprintf("%s/archive/%s/%s-%s", baseFolder, state.Type, id, dateSuffix)

			e.log("Archiving wiki page for deleted entity %s to %s", id, archivePath)

			err := e.Wiki.MovePage(state.WikiPath, archivePath)
			if err != nil {
				e.log("Failed to archive wiki page %s: %v", state.WikiPath, err)
				continue
			}

			state.WikiPath = archivePath
			state.Archived = true
			e.DB.UpdateSyncState(&state)
		}
	}

	e.log("Sync cycle completed successfully.")
	return nil
}

// TemplateData embeds PVEEntity to expose its fields directly to templates
type TemplateData struct {
	internal.PVEEntity
}

// RenderTemplate renders a template for an entity
func (e *Engine) RenderTemplate(entity internal.PVEEntity) (string, error) {
	var templateStr string
	err := e.DB.Conn.QueryRow("SELECT content FROM templates WHERE type = ?", string(entity.Type)).Scan(&templateStr)

	if err != nil {
		templateStr = fmt.Sprintf("# {{.Name}}\nStatus: {{.Status}}\nType: %s", entity.Type)
	}

	e.log("DEBUG: Rendering template for entity type=%s", entity.Type)

	// Helper function to format sizes
	formatMB := func(mb int) string {
		bytes := int64(mb) * 1024 * 1024
		if bytes <= 0 {
			return "0 B"
		}
		units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
		unitIndex := 0
		size := float64(bytes)
		for size >= 1024 && unitIndex < len(units)-1 {
			size /= 1024
			unitIndex++
		}
		if unitIndex == 0 {
			return fmt.Sprintf("%.0f %s", size, units[unitIndex])
		}
		return fmt.Sprintf("%.2f %s", size, units[unitIndex])
	}

	tmpl, err := template.New(string(entity.Type)).Funcs(template.FuncMap{
		"FormatSize": func(b int64) string {
			if b <= 0 {
				return "0 B"
			}
			units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
			unitIndex := 0
			size := float64(b)
			for size >= 1024 && unitIndex < len(units)-1 {
				size /= 1024
				unitIndex++
			}
			if unitIndex == 0 {
				return fmt.Sprintf("%.0f %s", size, units[unitIndex])
			}
			return fmt.Sprintf("%.2f %s", size, units[unitIndex])
		},
		"FormatMB":    formatMB,
		"FormatBytes": proxmox.FormatBytes,
	}).Parse(templateStr)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	data := TemplateData{entity}
	err = tmpl.Execute(&buf, data)
	if err != nil {
		return "", err
	}

	return buf.String(), nil
}
