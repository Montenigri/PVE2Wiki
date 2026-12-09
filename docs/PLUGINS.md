# Plugin Development Guide

PVE2Wiki uses a provider-based architecture that separates data sources (infrastructure providers) from destinations (wiki providers). This design allows adding support for new platforms without modifying core sync logic.

## Architecture Overview

```
                    ┌─────────────────┐
                    │   Sync Engine   │
                    └──────┬────────┘
                           │
            ┌──────────────┴──────────────┐
            │                           │
    ┌──────▼──────┐           ┌──────▼──────┐
    │  Provider  │           │ Destination │
    │(Proxmox)  │           │ (Wiki.js)   │
    └───────────┘           └────────────┘
```

- **Infrastructure Provider**: Fetches entities from hypervisors (Proxmox, VMware, etc.)
- **Wiki Destination**: Pushes content to documentation platforms (Wiki.js, BookStack, etc.)

## Core Interfaces

### InfrastructureProvider

Source: `internal/interfaces.go`

```go
type InfrastructureProvider interface {
    GetNodes() ([]PVEEntity, error)
    GetVMs() ([]PVEEntity, error)
    GetLXCs() ([]PVEEntity, error)
    GetStorage() ([]PVEEntity, error)
    GetClusterStatus() ([]PVEEntity, error)
    GetCephHealth() (*PVEEntity, error)
    GetDisks() ([]PVEEntity, error)
}
```

### WikiProvider

Source: `internal/interfaces.go`

```go
type WikiProvider interface {
    CreatePage(path string, content string, title string) error
    UpdatePage(path string, content string) error
    MovePage(oldPath string, newPath string) error
    DeletePage(path string) error
}
```

### PVEEntity Structure

```go
type PVEEntity struct {
    ID           string
    Name         string
    Type         EntityType  // "vm", "lxc", "node", "storage", "disk"
    Status       string
    Node        string
    Cores       int
    MemoryMB    int
    TotalDisk   int64
    IPAddress  string    // Also used for content types (storage), model (disk)
    Nodes      string    // Comma-separated nodes (storage)
    Hash       string    // For change detection
    HardwareInfo *NodeHardwareInfo
}
```

## Creating a New Infrastructure Provider

Example: VMware vSphere or XCP-ng.

### 1. Create Provider Package

```go
// internal/myprovider/client.go
package myprovider

import (
    "fmt"
    "github.com/Montenigri/pve2wiki/internal"
)

type MyProviderClient struct {
    URL    string
    Token  string
    Secret string
    // Add client fields
}

func NewClient(url, token, secret string) *MyProviderClient {
    return &MyProviderClient{
        URL:    url,
        Token:  token,
        Secret: secret,
    }
}
```

### 2. Implement InfrastructureProvider Interface

```go
func (p *MyProviderClient) GetNodes() ([]internal.PVEEntity, error) {
    // Fetch nodes from API
    // Convert to PVEEntity format
    entities := []internal.PVEEntity{
        {
            ID:       "node1",
            Name:     "node1",
            Type:     internal.TypeNode,
            Status:   "online",
            MemoryMB: 65536,
        },
    }
    return entities, nil
}

func (p *MyProviderClient) GetVMs() ([]internal.PVEEntity, error) {
    // Fetch VMs from API
    return []internal.PVEEntity{}, nil
}

func (p *MyProviderClient) GetLXCs() ([]internal.PVEEntity, error) {
    return []internal.PVEEntity{}, nil
}

func (p *MyProviderClient) GetStorage() ([]internal.PVEEntity, error) {
    return []internal.PVEEntity{}, nil
}

func (p *MyProviderClient) GetClusterStatus() ([]internal.PVEEntity, error) {
    return []internal.PVEEntity{}, nil
}

func (p *MyProviderClient) GetCephHealth() (*internal.PVEEntity, error) {
    return nil, nil
}

func (p *MyProviderClient) GetDisks() ([]internal.PVEEntity, error) {
    return []internal.PVEEntity{}, nil
}
```

### 3. Register in Main

Update `cmd/pve2wiki/main.go`:

```go
// Add provider selection logic
var provider internal.InfrastructureProvider

switch providerType {
case "proxmox":
    provider = proxmox.NewProxmoxClient(url, tokenID, secret, insecure)
case "myprovider":
    provider = myprovider.NewClient(url, tokenID, secret)
default:
    log.Fatalf("Unknown provider: %s", providerType)
}

sharedEngine := sync.NewEngine(db, provider, wikiClient, addLog)
```

## Creating a New Destination Plugin

Example: BookStack, Notion, or Discord webhook.

### 1. Create Destination Package

```go
// internal/bookstack/client.go
package bookstack

import (
    "bytes"
    "encoding/json"
    "fmt"
    "net/http"
)

type BookStackClient struct {
    URL   string
    Token string
    HTTP  *http.Client
}

func NewClient(url, token string) *BookStackClient {
    return &BookStackClient{
        URL:   url,
        Token: token,
        HTTP: &http.Client{Timeout: 30},
    }
}
```

### 2. Implement WikiProvider Interface

```go
func (b *BookStackClient) CreatePage(path string, content string, title string) error {
    // Parse path to get book/chapter
    pageData := map[string]interface{}{
        "title":      title,
        "html":      content, // BookStack uses HTML
        "book_id":    b.getBookID(path),
        "chapter_id":  b.getChapterID(path),
    }
    
    body, _ := json.Marshal(pageData)
    req, _ := http.NewRequest("POST", b.URL+"/api/pages", bytes.NewBuffer(body))
    req.Header.Set("Authorization", "Token "+b.Token)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := b.HTTP.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode >= 400 {
        return fmt.Errorf("BookStack API error: %d", resp.StatusCode)
    }
    return nil
}

func (b *BookStackClient) UpdatePage(path string, content string) error {
    // Get page ID from path
    pageID, err := b.getPageID(path)
    if err != nil {
        return err
    }
    
    pageData := map[string]interface{}{
        "html": content,
    }
    body, _ := json.Marshal(pageData)
    
    req, _ := http.NewRequest("PUT", b.URL+"/api/pages/"+fmt.Sprint(pageID), bytes.NewBuffer(body))
    req.Header.Set("Authorization", "Token "+b.Token)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := b.HTTP.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode >= 400 {
        return fmt.Errorf("BookStack API error: %d", resp.StatusCode)
    }
    return nil
}

func (b *BookStackClient) MovePage(oldPath string, newPath string) error {
    // Get page ID
    pageID, err := b.getPageID(oldPath)
    if err != nil {
        return err
    }
    
    moveData := map[string]interface{}{
        "book_id":    b.getBookID(newPath),
        "chapter_id": b.getChapterID(newPath),
    }
    body, _ := json.Marshal(moveData)
    
    req, _ := http.NewRequest("PUT", b.URL+"/api/pages/"+fmt.Sprint(pageID)+"/move", bytes.NewBuffer(body))
    req.Header.Set("Authorization", "Token "+b.Token)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := b.HTTP.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    return nil
}

func (b *BookStackClient) DeletePage(path string) error {
    pageID, err := b.getPageID(path)
    if err != nil {
        return err
    }
    
    req, _ := http.NewRequest("DELETE", b.URL+"/api/pages/"+fmt.Sprint(pageID), nil)
    req.Header.Set("Authorization", "Token "+b.Token)
    
    resp, err := b.HTTP.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    return nil
}
```

### 3. Helper Methods

```go
func (b *BookStackClient) getBookID(path string) int {
    // Parse "book/chapter/page" path
    // Query BookStack API and return book ID
    return 1
}

func (b *BookStackClient) getChapterID(path string) int {
    // Return chapter ID or 0 for root
    return 0
}

func (b *BookStackClient) getPageID(path string) (int, error) {
    // Query BookStack API to find page by path
    return 0, fmt.Errorf("page not found")
}
```

## Example: Discord Webhook (Simple Destination)

For simple integrations like Discord webhooks:

```go
// internal/discord/client.go
package discord

import (
    "bytes"
    "encoding/json"
    "fmt"
    "net/http"
)

type DiscordClient struct {
    WebhookURL string
    HTTP     *http.Client
}

func NewClient(webhookURL string) *DiscordClient {
    return &DiscordClient{
        WebhookURL: webhookURL,
        HTTP:     &http.Client{Timeout: 10},
    }
}

type DiscordEmbed struct {
    Title       string `json:"title"`
    Description string `json:"description"`
    Color       int    `json:"color"`
}

type DiscordPayload struct {
    Embeds []DiscordEmbed `json:"embeds"`
}

func (d *DiscordClient) CreatePage(path string, content string, title string) error {
    // Discord doesn't support CreatePage - use for notifications only
    return d.SendNotification(title, content)
}

func (d *DiscordClient) UpdatePage(path string, content string) error {
    return nil // Not applicable
}

func (d *DiscordClient) MovePage(oldPath, newPath string) error {
    return nil // Not applicable
}

func (d *DiscordClient) DeletePage(path string) error {
    return d.SendNotification("Page Deleted", path)
}

func (d *DiscordClient) SendNotification(title, description string) error {
    payload := DiscordPayload{
        Embeds: []DiscordEmbed{
            {
                Title:       title,
                Description: description,
                Color:       0x7289DA,
            },
        },
    }
    
    body, _ := json.Marshal(payload)
    resp, err := d.HTTP.Post(d.WebhookURL, "application/json", bytes.NewBuffer(body))
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode >= 400 {
        return fmt.Errorf("Discord webhook error: %d", resp.StatusCode)
    }
    return nil
}
```

## Adding Configuration Support

Update `internal/config/db.go` to store new provider settings:

```go
// Add to settings table queries
`CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT
);`

// New provider settings
func (db *DB) SaveProviderType(providerType string) error {
    _, err := db.Conn.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
        "provider_type", providerType)
    return err
}
```

Update `cmd/pve2wiki/main.go`:

```go
providerType, _ := db.GetSetting("provider_type")
destinationType, _ := db.GetSetting("destination_type")
```

## Plugin Interface Registry (Future)

For a full plugin system, implement a registry pattern:

```go
// internal/plugins/registry.go
package plugins

var providers = make(map[string]func() interface{})

// RegisterInfrastructureProvider registers a new provider
func RegisterInfrastructureProvider(name string, factory func() interface{}) {
    providers[name] = factory
}

// RegisterDestination registers a new destination
func RegisterDestination(name string, factory func() interface{}) {
    providers[name] = factory
}

func init() {
    RegisterInfrastructureProvider("proxmox", func() interface{} { return &proxmox.ProxmoxClient{} })
    RegisterDestination("wikijs", func() interface{} { return &wikijs.WikiClient{} })
}
```

## API Requirements Checklist

When creating a new provider, ensure:

- [ ] Implements full `InfrastructureProvider` or `WikiProvider` interface
- [ ] Handles authentication (API tokens, OAuth, etc.)
- [ ] Handles connection errors gracefully
- [ ] Includes timeout configuration
- [ ] Provides meaningful error messages
- [ ] Falls back correctly when optional data unavailable
- [ ] Tests with real API endpoints

## Testing Plugins

```go
func TestProvider(t *testing.T) {
    client := NewClient("https://api.example.com", "token")
    
    entities, err := client.GetNodes()
    if err != nil {
        t.Fatalf("Failed to get nodes: %v", err)
    }
    
    if len(entities) == 0 {
        t.Log("No nodes returned")
    }
}
```

## Contributing Plugins

To contribute a new plugin:

1. Create package under `internal/<pluginname>/`
2. Implement required interfaces
3. Add configuration fields to settings schema
4. Update main.go to support provider selection
5. Document in this guide
6. Submit pull request