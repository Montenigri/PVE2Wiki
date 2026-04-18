package internal

// EntityType represents the type of Proxmox resource
type EntityType string

const (
	TypeNode    EntityType = "node"
	TypeVM      EntityType = "vm"
	TypeLXC     EntityType = "lxc"
	TypeStorage EntityType = "storage"
)

// PVEEntity represents a normalized resource from Proxmox
type PVEEntity struct {
	ID        string     // e.g., "100", "pve1"
	Name      string     // e.g., "web-server"
	Type      EntityType // "vm", "lxc", "node", "storage"
	Status    string     // "running", "stopped"
	Node      string     // which node it's on
	Cores     int
	MemoryMB  int
	IPAddress string // "N/A" if guest agent missing
	Hash      string // MD5 or SHA256 of the above fields to detect changes
}

// InfrastructureProvider defines methods to fetch resources
type InfrastructureProvider interface {
	GetNodes() ([]PVEEntity, error)
	GetVMs() ([]PVEEntity, error)
	GetLXCs() ([]PVEEntity, error)
	GetStorage() ([]PVEEntity, error)
}

// WikiProvider defines methods to push documentation
type WikiProvider interface {
	CreatePage(path string, content string, title string) error
	UpdatePage(path string, content string) error
	MovePage(oldPath string, newPath string) error
	DeletePage(path string) error
}

// SyncState tracks what has been synced to avoid redundant API calls
type SyncState struct {
	ID       string
	Type     EntityType
	Hash     string
	WikiPath string
	Archived bool
}
