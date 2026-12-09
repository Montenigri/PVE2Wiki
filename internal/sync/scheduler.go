package sync

import (
	"log"
	"strconv"
	"time"

	"github.com/Montenigri/pve2wiki/internal/config"
)

func StartScheduler(db *config.DB, engine *Engine) {
	go func() {
		for {
			intervalStr, _ := db.GetSetting("sync_interval")
			interval, err := strconv.Atoi(intervalStr)
			if err != nil || interval <= 0 {
				interval = 15 // Default to 15 minutes if not set or invalid
			}

			log.Printf("Scheduler waiting %d minutes before next sync...", interval)
			time.Sleep(time.Duration(interval) * time.Minute)

			proxmoxURL, _ := db.GetSetting("proxmox_url")
			wikiURL, _ := db.GetSetting("wiki_url")

			if proxmoxURL == "" || wikiURL == "" {
				log.Println("Scheduler: Missing settings, skipping sync.")
				continue
			}

			log.Println("Scheduler: Triggering automated sync...")
			if err := engine.RunSync(); err != nil {
				log.Printf("Scheduler Sync failed: %v", err)
			} else {
				db.SaveSetting("last_sync", time.Now().Format(time.RFC3339))
			}
		}
	}()
}
