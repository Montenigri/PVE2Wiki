package sync

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/Montenigri/pve2wiki/internal"
	"github.com/Montenigri/pve2wiki/internal/config"
	"github.com/Montenigri/pve2wiki/internal/proxmox"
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
				if strings.Contains(err.Error(), "entry already exists") || strings.Contains(err.Error(), "already exists") {
					e.log("Page exists, updating instead: %s", pveEntity.ID)
					err = e.Wiki.UpdatePage(wikiPath, content)
					if err != nil {
						e.log("Failed to update wiki page for %s: %v", pveEntity.ID, err)
						skippedCount++
						continue
					}
					entityJSON, _ := json.Marshal(pveEntity)
					newState := internal.SyncState{
						ID:         id,
						Type:       pveEntity.Type,
						Hash:       pveEntity.Hash,
						WikiPath:   wikiPath,
						Archived:   false,
						EntityData: string(entityJSON),
					}
					e.DB.UpdateSyncState(&newState)
					updatedCount++
					e.DB.SaveChangelog("updated", string(pveEntity.Type), pveEntity.ID, pveEntity.Name, "Refreshed template")
					e.log("Successfully refreshed wiki page for %s", pveEntity.ID)
				} else {
					e.log("Failed to create wiki page for %s: %v", pveEntity.ID, err)
					skippedCount++
					continue
				}
			} else {
				entityJSON, _ := json.Marshal(pveEntity)
				newState := internal.SyncState{
					ID:         id,
					Type:       pveEntity.Type,
					Hash:       pveEntity.Hash,
					WikiPath:   wikiPath,
					Archived:   false,
					EntityData: string(entityJSON),
				}
				e.DB.UpdateSyncState(&newState)
				createdCount++
				e.DB.SaveChangelog("created", string(pveEntity.Type), pveEntity.ID, pveEntity.Name, "Created wiki page")
				e.log("Successfully created wiki page for %s", pveEntity.ID)
			}
		} else if state.Hash != pveEntity.Hash {
			e.log("Updating wiki page for %s (%s) - hash changed (old: %s, new: %s)", pveEntity.Name, pveEntity.ID, state.Hash[:8], pveEntity.Hash[:8])

			_, _, oldEntityData, _ := e.DB.GetEntityByID(id)
			var oldEntity internal.PVEEntity
			if oldEntityData != "" && oldEntityData != "{}" {
				json.Unmarshal([]byte(oldEntityData), &oldEntity)
			}
			diff := computeDiff(oldEntity, pveEntity)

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
			entityJSON, _ := json.Marshal(pveEntity)
			state.EntityData = string(entityJSON)
			e.DB.UpdateSyncState(&state)
			updatedCount++
			e.DB.SaveChangelog("updated", string(pveEntity.Type), pveEntity.ID, pveEntity.Name, diff)
			e.log("Successfully updated wiki page for %s", pveEntity.ID)
		} else {
			e.log("Skipping %s (hash: %s... == %s...)", pveEntity.ID, state.Hash[:8], pveEntity.Hash[:8])
			skippedCount++
		}
	}
	e.log("Sync summary: %d created, %d updated, %d skipped (no change)", createdCount, updatedCount, skippedCount)

	for id, state := range dbMap {
		_, inPVE := pveMap[id]

		if !inPVE && !state.Archived {
			dateSuffix := time.Now().Format("2006-01-02")
			extractName := strings.ReplaceAll(state.WikiPath, "pve2wiki/", "")
			archivePath := fmt.Sprintf("%s/archive/%s/%s - %s", baseFolder, state.Type, extractName, dateSuffix)

			e.log("Archiving wiki page for deleted entity %s to %s", id, archivePath)

			err := e.Wiki.MovePage(state.WikiPath, archivePath)
			if err != nil {
				e.log("Failed to archive wiki page %s: %v", state.WikiPath, err)
				continue
			}

			state.WikiPath = archivePath
			state.Archived = true
			e.DB.UpdateSyncState(&state)
			e.DB.SaveChangelog("deleted", string(state.Type), state.ID, id, "Moved to archive")
			e.log("Successfully archived wiki page for deleted entity %s", id)
		}
	}

	// Update changelog wiki page
	if err := e.syncChangelog(); err != nil {
		e.log("Failed to update changelog page: %v", err)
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
		"EntityHistory": func(id string) string {
			history, _ := e.GetEntityHistory(id)
			return history
		},
		"PCIMainDevices": func(pci []internal.PCIInfo) []internal.PCIInfo {
			var result []internal.PCIInfo
			for _, p := range pci {
				if p.DeviceName != "" {
					result = append(result, p)
				}
			}
			return result
		},
		"PCIOtherDevices": func(pci []internal.PCIInfo) []internal.PCIInfo {
			var result []internal.PCIInfo
			for _, p := range pci {
				if p.DeviceName == "" {
					result = append(result, p)
				}
			}
			return result
		},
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

// GetEntityHistory returns formatted history string for an entity (newest first)
func (e *Engine) GetEntityHistory(entityID string) (string, error) {
	entries, err := e.DB.GetEntityChanges(entityID, 10)
	if err != nil || len(entries) == 0 {
		return "", nil
	}

	// Already newest first from DB (ORDER BY timestamp DESC)
	var history string
	for _, entry := range entries {
		timestamp := entry.Timestamp
		if len(timestamp) > 10 {
			timestamp = timestamp[:10]
		}
		details := entry.Details
		if details == "" {
			details = "Updated wiki page"
		}
		if entry.Action == "created" {
			history += fmt.Sprintf("- **%s**: Created\n", timestamp)
		} else if entry.Action == "deleted" {
			history += fmt.Sprintf("- **%s**: Deleted (archived)\n", timestamp)
		} else {
			history += fmt.Sprintf("- **%s**: %s\n", timestamp, details)
		}
	}
	return history, nil
}

// ChangelogData holds changelog entries for the template
type ChangelogData struct {
	Entries []config.ChangelogEntry
}

// syncChangelog syncs the changelog to Wiki.js
func (e *Engine) syncChangelog() error {
	entries, err := e.DB.GetChangelog(50)
	if err != nil {
		return err
	}

	changelogData := ChangelogData{Entries: entries}

	templateStr, err := e.DB.GetTemplate("changelog")
	if err != nil || templateStr == "" {
		templateStr = "# Changelog\n\n| Date | Action | Type | Name | Details |\n|------|--------|------|------|--------|\n{{range .Entries}}| {{.Timestamp}} | {{.Action}} | {{.EntityType}} | {{.EntityName}} | {{.Details}} |\n{{end}}"
	}

	tmpl, err := template.New("changelog").Parse(templateStr)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, changelogData); err != nil {
		return err
	}

	content := buf.String()

	// Try to update existing changelog page, create if not exists
	err = e.Wiki.UpdatePage("pve2wiki/changelog", content)
	if err != nil {
		// Create if update fails
		err = e.Wiki.CreatePage("pve2wiki/changelog", content, "Changelog")
		if err != nil {
			return err
		}
	}

	e.log("Updated changelog page with %d entries", len(entries))
	return nil
}

// computeDiff compares old and new entity values and returns diff details (GitHub style)
func computeDiff(oldE internal.PVEEntity, newE internal.PVEEntity) string {
	var changes []string

	if oldE.Status != newE.Status {
		changes = append(changes, fmt.Sprintf("status: %s → %s", oldE.Status, newE.Status))
	}
	if oldE.Cores != newE.Cores {
		changes = append(changes, fmt.Sprintf("cores: %d → %d", oldE.Cores, newE.Cores))
	}
	if oldE.MemoryMB != newE.MemoryMB {
		changes = append(changes, fmt.Sprintf("RAM: %dMB → %dMB", oldE.MemoryMB, newE.MemoryMB))
	}
	if oldE.IPAddress != newE.IPAddress {
		changes = append(changes, fmt.Sprintf("IP: %s → %s", oldE.IPAddress, newE.IPAddress))
	}
	if oldE.Node != newE.Node {
		changes = append(changes, fmt.Sprintf("node: %s → %s", oldE.Node, newE.Node))
	}
	if oldE.TotalDisk != newE.TotalDisk {
		oldSize := proxmox.FormatBytes(oldE.TotalDisk)
		newSize := proxmox.FormatBytes(newE.TotalDisk)
		changes = append(changes, fmt.Sprintf("disk: %s → %s", oldSize, newSize))
	}

	if len(changes) == 0 {
		return "Updated wiki page"
	}
	return strings.Join(changes, ", ")
}
