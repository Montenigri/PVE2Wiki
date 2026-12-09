package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"github.com/Montenigri/pve2wiki/internal/config"
	"github.com/Montenigri/pve2wiki/internal/proxmox"
	syncer "github.com/Montenigri/pve2wiki/internal/sync"
	"github.com/Montenigri/pve2wiki/internal/wikijs"
	"github.com/Montenigri/pve2wiki/web"
)

const (
	defaultBaseFolder = "pve2wiki"
	defaultInterval   = 15
	templateTypes     = "vm,lxc,node,storage,disk,changelog"
)

type settingsPayload struct {
	ProxmoxURL      string `json:"proxmoxUrl"`
	ProxmoxTokenID  string `json:"proxmoxTokenId"`
	ProxmoxSecret   string `json:"proxmoxSecret"`
	ProxmoxInsecure bool   `json:"proxmoxInsecure"`
	WikiURL         string `json:"wikiUrl"`
	WikiToken       string `json:"wikiToken"`
	BaseFolder      string `json:"baseFolder"`
	SyncInterval    int    `json:"syncInterval"`
	AuthUsername    string `json:"authUsername"`
	AuthPassword    string `json:"authPassword"`
}

var syncMu sync.Mutex

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "server" {
		args = args[1:]
	}

	flags := flag.NewFlagSet("pve2wiki", flag.ExitOnError)
	port := flags.Int("port", envInt("PORT", 8080), "HTTP listen port")
	dbPath := flags.String("db", envString("DB_PATH", "pve2wiki.db"), "SQLite database path")
	_ = flags.Parse(args)

	db, err := config.InitDB(*dbPath)
	if err != nil {
		log.Fatalf("Failed to open database %s: %v", *dbPath, err)
	}
	seedSettingsFromEnv(db)

	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Logger())
	e.Use(middleware.Recover())
	e.Use(uiBasicAuth(db))

	api := e.Group("/api")
	api.GET("/stats", statsHandler(db))
	api.GET("/settings", getSettingsHandler(db))
	api.POST("/settings", saveSettingsHandler(db))
	api.GET("/templates", getTemplatesHandler(db))
	api.POST("/templates", saveTemplatesHandler(db))
	api.GET("/test/proxmox", testProxmoxHandler(db))
	api.GET("/test/wiki", testWikiHandler(db))
	api.POST("/sync/now", triggerSyncHandler(db, false))
	api.POST("/sync/force", triggerSyncHandler(db, true))

	dist, err := fs.Sub(web.FS, "ui/dist")
	if err != nil {
		log.Fatalf("Failed to open embedded UI: %v", err)
	}
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		msg := "UI assets are not built. Run: cd web/ui && npm ci && npm run build"
		e.GET("/*", func(c echo.Context) error { return c.String(http.StatusServiceUnavailable, msg) })
	} else {
		files := http.FileServer(http.FS(dist))
		e.GET("/", echo.WrapHandler(files))
		e.GET("/*", echo.WrapHandler(files))
	}

	syncer.StartScheduler(db, func() error { return runSync(db, false) })

	log.Printf("PVE2Wiki listening on http://localhost:%d (database: %s)", *port, *dbPath)
	if err := e.Start(fmt.Sprintf(":%d", *port)); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Server stopped: %v", err)
	}
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func setting(db *config.DB, key, fallback string) string {
	value, err := db.GetSetting(key)
	if err != nil || value == "" {
		return fallback
	}
	return value
}

// seedSettingsFromEnv imports the documented environment variables on first run.
func seedSettingsFromEnv(db *config.DB) {
	pairs := map[string]string{
		"proxmox_url":      os.Getenv("PROXMOX_URL"),
		"proxmox_token_id": envString("PROXMOX_TOKEN_ID", os.Getenv("PROXMOX_USER")),
		"proxmox_secret":   os.Getenv("PROXMOX_SECRET"),
		"proxmox_insecure": os.Getenv("PROXMOX_INSECURE"),
		"wiki_url":         os.Getenv("WIKI_URL"),
		"wiki_token":       os.Getenv("WIKI_TOKEN"),
		"base_folder":      os.Getenv("BASE_FOLDER"),
		"sync_interval":    os.Getenv("SYNC_INTERVAL"),
		"auth_username":    os.Getenv("AUTH_USERNAME"),
		"auth_password":    os.Getenv("AUTH_PASSWORD"),
	}
	for key, value := range pairs {
		if value == "" {
			continue
		}
		if current, _ := db.GetSetting(key); current == "" {
			_ = db.SaveSetting(key, value)
		}
	}
}

func uiBasicAuth(db *config.DB) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			username := setting(db, "auth_username", "")
			if username == "" {
				return next(c)
			}
			user, pass, ok := c.Request().BasicAuth()
			if !ok || user != username || pass != setting(db, "auth_password", "") {
				c.Response().Header().Set("WWW-Authenticate", `Basic realm="PVE2Wiki"`)
				return c.String(http.StatusUnauthorized, "Unauthorized")
			}
			return next(c)
		}
	}
}

func getSettings(db *config.DB) settingsPayload {
	interval, _ := strconv.Atoi(setting(db, "sync_interval", strconv.Itoa(defaultInterval)))
	if interval <= 0 {
		interval = defaultInterval
	}
	return settingsPayload{
		ProxmoxURL:      setting(db, "proxmox_url", ""),
		ProxmoxTokenID:  setting(db, "proxmox_token_id", ""),
		ProxmoxSecret:   setting(db, "proxmox_secret", ""),
		ProxmoxInsecure: setting(db, "proxmox_insecure", "false") == "true",
		WikiURL:         setting(db, "wiki_url", ""),
		WikiToken:       setting(db, "wiki_token", ""),
		BaseFolder:      setting(db, "base_folder", defaultBaseFolder),
		SyncInterval:    interval,
		AuthUsername:    setting(db, "auth_username", ""),
		AuthPassword:    setting(db, "auth_password", ""),
	}
}

func getSettingsHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		return c.JSON(http.StatusOK, getSettings(db))
	}
}

func saveSettingsHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		var payload settingsPayload
		if err := c.Bind(&payload); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		interval := payload.SyncInterval
		if interval <= 0 {
			interval = defaultInterval
		}
		values := map[string]string{
			"proxmox_url":      strings.TrimSpace(payload.ProxmoxURL),
			"proxmox_token_id": strings.TrimSpace(payload.ProxmoxTokenID),
			"proxmox_secret":   payload.ProxmoxSecret,
			"proxmox_insecure": strconv.FormatBool(payload.ProxmoxInsecure),
			"wiki_url":         strings.TrimSpace(payload.WikiURL),
			"wiki_token":       payload.WikiToken,
			"base_folder":      strings.Trim(strings.TrimSpace(payload.BaseFolder), "/"),
			"sync_interval":    strconv.Itoa(interval),
			"auth_username":    payload.AuthUsername,
			"auth_password":    payload.AuthPassword,
		}
		for key, value := range values {
			if err := db.SaveSetting(key, value); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "saved"})
	}
}

func getTemplatesHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		result := make(map[string]string)
		for _, entityType := range strings.Split(templateTypes, ",") {
			content, err := db.GetTemplate(entityType)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			result[entityType] = content
		}
		return c.JSON(http.StatusOK, result)
	}
}

func saveTemplatesHandler(db *config.DB) echo.HandlerFunc {
	allowed := make(map[string]bool)
	for _, entityType := range strings.Split(templateTypes, ",") {
		allowed[entityType] = true
	}
	return func(c echo.Context) error {
		var payload map[string]string
		if err := c.Bind(&payload); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		for entityType, content := range payload {
			if !allowed[entityType] {
				continue
			}
			if err := db.SaveTemplate(entityType, content); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "saved"})
	}
}

func testProxmoxHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		proxmoxURL := setting(db, "proxmox_url", "")
		tokenID := setting(db, "proxmox_token_id", "")
		secret := setting(db, "proxmox_secret", "")
		if proxmoxURL == "" || tokenID == "" || secret == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Proxmox URL, token ID and secret are required"})
		}
		client := proxmox.NewProxmoxClient(proxmoxURL, tokenID, secret, setting(db, "proxmox_insecure", "false") == "true")
		nodes, err := client.GetNodes()
		if err != nil {
			return c.JSON(http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]interface{}{"status": "ok", "nodes": len(nodes)})
	}
}

func testWikiHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		client := wikijs.NewWikiClient(setting(db, "wiki_url", ""), setting(db, "wiki_token", ""))
		if client.BaseURL == "" || client.Token == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Wiki.js endpoint and token are required"})
		}
		if err := client.Ping(); err != nil {
			return c.JSON(http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

func triggerSyncHandler(db *config.DB, force bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		if _, err := buildEngine(db); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		go func() {
			if err := runSync(db, force); err != nil {
				log.Printf("Sync failed: %v", err)
			}
		}()
		return c.JSON(http.StatusAccepted, map[string]string{"status": "started"})
	}
}

func buildEngine(db *config.DB) (*syncer.Engine, error) {
	proxmoxURL := setting(db, "proxmox_url", "")
	tokenID := setting(db, "proxmox_token_id", "")
	secret := setting(db, "proxmox_secret", "")
	if proxmoxURL == "" || tokenID == "" || secret == "" {
		return nil, errors.New("Proxmox URL, token ID and secret are required")
	}
	wikiURL := setting(db, "wiki_url", "")
	wikiToken := setting(db, "wiki_token", "")
	if wikiURL == "" || wikiToken == "" {
		return nil, errors.New("Wiki.js endpoint and token are required")
	}
	pve := proxmox.NewProxmoxClient(proxmoxURL, tokenID, secret, setting(db, "proxmox_insecure", "false") == "true")
	wiki := wikijs.NewWikiClient(wikiURL, wikiToken)
	return syncer.NewEngine(db, pve, wiki, log.Printf), nil
}

func runSync(db *config.DB, force bool) error {
	syncMu.Lock()
	defer syncMu.Unlock()

	engine, err := buildEngine(db)
	if err != nil {
		return err
	}
	if force {
		if _, err := db.Conn.Exec("DELETE FROM sync_state"); err != nil {
			return err
		}
	}
	if err := engine.RunSync(); err != nil {
		return err
	}
	return db.SaveSetting("last_sync", time.Now().Format(time.RFC3339))
}

func statsHandler(db *config.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		stats := map[string]interface{}{
			"nodes": 0, "vms": 0, "lxcs": 0, "storage": 0, "lastSync": "never",
		}
		rows, err := db.Conn.Query("SELECT type, COUNT(*) FROM sync_state WHERE archived = 0 GROUP BY type")
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		defer rows.Close()
		for rows.Next() {
			var entityType string
			var count int
			if err := rows.Scan(&entityType, &count); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			switch entityType {
			case "node":
				stats["nodes"] = count
			case "vm":
				stats["vms"] = count
			case "lxc":
				stats["lxcs"] = count
			case "storage":
				stats["storage"] = count
			}
		}
		if lastSync := setting(db, "last_sync", ""); lastSync != "" {
			stats["lastSync"] = lastSync
		}
		return c.JSON(http.StatusOK, stats)
	}
}
