package internal

// EntityType represents the type of Proxmox resource
type EntityType string

const (
	TypeNode    EntityType = "node"
	TypeVM      EntityType = "vm"
	TypeLXC     EntityType = "lxc"
	TypeStorage EntityType = "storage"
	TypeDisk    EntityType = "disk"
)

// NetworkInfo represents network interface information
type NetworkInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	Address string `json:"address"`
	MAC     string `json:"mac"`
	MTU     int    `json:"mtu"`
	Active  bool   `json:"active"`
}

// PCIInfo represents PCI device information (GPU, network cards, etc.)
type PCIInfo struct {
	ID              string `json:"id"`
	Vendor          string `json:"vendor"`
	VendorName      string `json:"vendor_name"`
	Device          string `json:"device"`
	DeviceName      string `json:"device_name"`
	Class           string `json:"class"`
	IOMMUGroup      int    `json:"iommu_group"`
	SubsystemDevice string `json:"subsystem_device"`
}

// NodeHardwareInfo contains all hardware info for a node
type NodeHardwareInfo struct {
	Networks []NetworkInfo `json:"networks"`
	PCI      []PCIInfo     `json:"pci"`
}

// PVEEntity represents a normalized resource from Proxmox
type PVEEntity struct {
	ID           string     // e.g., "100", "pve1"
	Name         string     // e.g., "web-server"
	Type         EntityType // "vm", "lxc", "node", "storage", "disk"
	Status       string     // "running", "stopped"
	Node         string     // which node it's on
	Cores        int
	MemoryMB     int
	TotalDisk    int64             // raw bytes for disks, 0 for others
	IPAddress    string            // Stores content types for storage, model for disks
	Nodes        string            // Comma-separated list of nodes (for storage templates)
	Hash         string            // MD5 or SHA256 of the above fields to detect changes
	HardwareInfo *NodeHardwareInfo // Hardware details for nodes (network, PCI)
}

// InfrastructureProvider defines methods to fetch resources
type InfrastructureProvider interface {
	GetNodes() ([]PVEEntity, error)
	GetVMs() ([]PVEEntity, error)
	GetLXCs() ([]PVEEntity, error)
	GetStorage() ([]PVEEntity, error)
	GetClusterStatus() ([]PVEEntity, error)
	GetCephHealth() (*PVEEntity, error)
	GetDisks() ([]PVEEntity, error)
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
	ID         string
	Type       EntityType
	Hash       string
	WikiPath   string
	Archived   bool
	EntityData string // JSON serialized entity for diff tracking
}

// StorageHistory tracks storage statistics over time
type StorageHistory struct {
	Node         string
	StorageName  string
	Timestamp    string // Stored as string for simplicity, could be time.Time
	TotalBytes   int64
	UsedBytes    int64
	ContentTypes string // Comma-separated list of content types (images, rootdir, vztmpl, etc)
}

// HealthHistory tracks health status of components over time
type HealthHistory struct {
	Component string // "ceph", "corosync", "node", "disk"
	ItemID    string // e.g. "OSD.4" or "/dev/sda"
	Timestamp string // Stored as string for simplicity
	Status    string // e.g. "HEALTH_OK", "SMART_FAILED", "PASSED"
	Details   string // JSON details or descriptive text
}
