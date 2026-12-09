package proxmox

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Montenigri/pve2wiki/internal"
)

// FormatBytes converts bytes to human-readable format (KB, MB, GB, TB, etc)
func FormatBytes(bytes int64) string {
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

type ProxmoxClient struct {
	BaseURL                string
	TokenID                string
	Secret                 string
	HTTP                   *http.Client
	storageHistoryCallback func(*internal.StorageHistory)
	healthHistoryCallback  func(*internal.HealthHistory)
}

func NewProxmoxClient(url, tokenID, secret string, insecure bool) *ProxmoxClient {
	// Ensure URL has a scheme
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	// Remove trailing slash if present
	url = strings.TrimSuffix(url, "/")
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure},
	}
	return &ProxmoxClient{
		BaseURL: url,
		TokenID: tokenID,
		Secret:  secret,
		HTTP:    &http.Client{Transport: tr, Timeout: 30 * time.Second},
	}
}

func (p *ProxmoxClient) request(method, path string) ([]byte, error) {
	req, err := http.NewRequest(method, fmt.Sprintf("%s/api2/json%s", p.BaseURL, path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", p.TokenID, p.Secret))

	resp, err := p.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("proxmox API forbidden (403) - check token permissions for path: %s", path)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxmox API returned status %d for path %s: %s", resp.StatusCode, path, string(body))
	}

	return body, nil
}

// GetNodes fetches all nodes in the cluster with hardware info
func (p *ProxmoxClient) GetNodes() ([]internal.PVEEntity, error) {
	data, err := p.request("GET", "/nodes")
	if err != nil {
		return nil, err
	}

	var res struct {
		Data []struct {
			Node   string `json:"node"`
			Status string `json:"status"`
			MaxMem int    `json:"maxmem"`
		} `json:"data"`
	}

	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}

	var entities []internal.PVEEntity
	for _, n := range res.Data {
		hwInfo := p.GetNodeHardwareInfo(n.Node)
		entities = append(entities, internal.PVEEntity{
			ID:           n.Node,
			Name:         n.Node,
			Type:         internal.TypeNode,
			Status:       n.Status,
			MemoryMB:     n.MaxMem / 1024 / 1024,
			HardwareInfo: hwInfo,
		})
	}
	return entities, nil
}

// GetNodeHardwareInfo fetches network and PCI hardware info for a specific node
func (p *ProxmoxClient) GetNodeHardwareInfo(nodeName string) *internal.NodeHardwareInfo {
	info := &internal.NodeHardwareInfo{
		Networks: p.getNetworkInfo(nodeName),
		PCI:      p.getPCIInfo(nodeName),
	}
	return info
}

// NetworkAPIResponse represents the network API response structure
type NetworkAPIResponse struct {
	Data []struct {
		Iface   string `json:"iface"`
		Type    string `json:"type"`
		Active  int    `json:"active"`
		Status  string `json:"status"`
		Address string `json:"address"`
		MACAddr string `json:"mac"`
		MTU     int    `json:"mtu"`
	} `json:"data"`
}

// getNetworkInfo fetches network interfaces for a node
func (p *ProxmoxClient) getNetworkInfo(nodeName string) []internal.NetworkInfo {
	data, err := p.request("GET", fmt.Sprintf("/nodes/%s/network", nodeName))
	if err != nil {
		return nil
	}

	var res NetworkAPIResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil
	}

	var networks []internal.NetworkInfo
	for _, net := range res.Data {
		networks = append(networks, internal.NetworkInfo{
			Name:    net.Iface,
			Type:    net.Type,
			Status:  net.Status,
			Address: net.Address,
			MAC:     net.MACAddr,
			MTU:     net.MTU,
			Active:  net.Active == 1,
		})
	}
	return networks
}

// PCIResponse represents the PCI API response
type PCIResponse struct {
	Data []struct {
		ID              string `json:"id"`
		Vendor          string `json:"vendor"`
		VendorName      string `json:"vendor_name"`
		Device          string `json:"device"`
		DeviceName      string `json:"device_name"`
		Class           string `json:"class"`
		IOMMUGroup      int    `json:"iommugroup"`
		SubsystemDevice string `json:"subsystem_device"`
	} `json:"data"`
}

// getPCIInfo fetches PCI devices for a node
func (p *ProxmoxClient) getPCIInfo(nodeName string) []internal.PCIInfo {
	data, err := p.request("GET", fmt.Sprintf("/nodes/%s/hardware/pci", nodeName))
	if err != nil {
		return nil
	}

	var res PCIResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil
	}

	var pciDevices []internal.PCIInfo
	for _, pci := range res.Data {
		pciDevices = append(pciDevices, internal.PCIInfo{
			ID:              pci.ID,
			Vendor:          pci.Vendor,
			VendorName:      pci.VendorName,
			Device:          pci.Device,
			DeviceName:      pci.DeviceName,
			Class:           pci.Class,
			IOMMUGroup:      pci.IOMMUGroup,
			SubsystemDevice: pci.SubsystemDevice,
		})
	}
	return pciDevices
}

// GetVMs fetches VMs for all nodes
func (p *ProxmoxClient) GetVMs() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %v", err)
	}

	var allVMs []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/qemu", node.Name))
		if err != nil {
			log.Printf("WARNING: failed to get VMs from node %s: %v (token may lack PVEAuditor/PVEUser permission)", node.Name, err)
			continue
		}

		var res struct {
			Data []struct {
				VMID   int    `json:"vmid"`
				Name   string `json:"name"`
				Status string `json:"status"`
				Cpus   int    `json:"cpus"`
				MaxMem int    `json:"maxmem"`
			} `json:"data"`
		}

		if err := json.Unmarshal(data, &res); err != nil {
			log.Printf("WARNING: failed to parse VMs response: %v", err)
			continue
		}

		for _, vm := range res.Data {
			allVMs = append(allVMs, internal.PVEEntity{
				ID:        fmt.Sprintf("vm-%d", vm.VMID),
				Name:      vm.Name,
				Type:      internal.TypeVM,
				Status:    vm.Status,
				Node:      node.Name,
				Cores:     vm.Cpus,
				MemoryMB:  vm.MaxMem / 1024 / 1024,
				IPAddress: "N/A",
			})
		}
	}

	return allVMs, nil
}

func (p *ProxmoxClient) GetLXCs() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, err
	}

	var allLXCs []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/lxc", node.Name))
		if err != nil {
			continue
		}

		var res struct {
			Data []struct {
				VMID   int    `json:"vmid"`
				Name   string `json:"name"`
				Status string `json:"status"`
				Cpus   int    `json:"cpus"`
				MaxMem int    `json:"maxmem"`
			} `json:"data"`
		}

		if err := json.Unmarshal(data, &res); err != nil {
			return nil, err
		}

		for _, lxc := range res.Data {
			allLXCs = append(allLXCs, internal.PVEEntity{
				ID:        fmt.Sprintf("lxc-%d", lxc.VMID),
				Name:      lxc.Name,
				Type:      internal.TypeLXC,
				Status:    lxc.Status,
				Node:      node.Name,
				Cores:     lxc.Cpus,
				MemoryMB:  lxc.MaxMem / 1024 / 1024,
				IPAddress: "Managed by LXC Network",
			})
		}
	}

	return allLXCs, nil
}

// StorageInfo contains detailed storage information including content types
type StorageInfo struct {
	Storage string      `json:"storage"`
	Type    string      `json:"type"`
	Total   int64       `json:"total"`
	Used    int64       `json:"used"`
	Avail   int64       `json:"avail"`
	Content string      `json:"content"`
	Enabled interface{} `json:"enabled"` // Can be bool or int
	Node    string
}

// isStorageEnabled checks if storage is enabled, handling both bool and int types
func isStorageEnabled(enabled interface{}) bool {
	switch v := enabled.(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case int64:
		return v != 0
	case string:
		return v == "1" || v == "true"
	default:
		return true
	}
}

// GetStorage fetches storage for all nodes with content type information
func (p *ProxmoxClient) GetStorage() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %v", err)
	}

	var allStorage []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/storage", node.Name))
		if err != nil {
			log.Printf("WARNING: failed to get storage from node %s: %v", node.Name, err)
			continue
		}

		var res struct {
			Data []StorageInfo `json:"data"`
		}

		if err := json.Unmarshal(data, &res); err != nil {
			log.Printf("WARNING: failed to parse storage response: %v", err)
			continue
		}

		for _, st := range res.Data {
			if !isStorageEnabled(st.Enabled) {
				continue
			}
			allStorage = append(allStorage, internal.PVEEntity{
				ID:        fmt.Sprintf("storage-%s-%s", node.Name, st.Storage),
				Name:      st.Storage,
				Type:      internal.TypeStorage,
				Status:    "active",
				Node:      node.Name,
				Cores:     0,
				TotalDisk: st.Total,
				MemoryMB:  int(st.Total / 1024 / 1024),
				IPAddress: st.Content,
			})

			if p.storageHistoryCallback != nil {
				p.storageHistoryCallback(&internal.StorageHistory{
					Node:         node.Name,
					StorageName:  st.Storage,
					TotalBytes:   st.Total,
					UsedBytes:    st.Used,
					ContentTypes: st.Content,
					Timestamp:    time.Now().Format(time.RFC3339),
				})
			}
		}
	}

	return allStorage, nil
}

// DiskInfo contains detailed disk information including SMART status
type DiskInfo struct {
	Devpath string `json:"devpath"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Vendor  string `json:"vendor"`
	Model   string `json:"model"`
	Smart   struct {
		Enabled bool   `json:"enabled"`
		Status  string `json:"status"`
	} `json:"smart"`
}

// GetDisks fetches physical disk information including SMART status
func (p *ProxmoxClient) GetDisks() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, err
	}

	var allDisks []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/disks/list", node.Name))
		if err != nil {
			continue
		}

		var res struct {
			Data []DiskInfo `json:"data"`
		}

		if err := json.Unmarshal(data, &res); err != nil {
			return nil, err
		}

		for _, disk := range res.Data {
			allDisks = append(allDisks, internal.PVEEntity{
				ID:        fmt.Sprintf("disk-%s-%s", node.Name, disk.Devpath),
				Name:      disk.Devpath,
				Type:      internal.TypeDisk,
				Status:    disk.Smart.Status,
				Node:      node.Name,
				Cores:     0,
				TotalDisk: disk.Size,
				MemoryMB:  int(disk.Size / 1024 / 1024),
				IPAddress: disk.Model,
				Nodes:     disk.Vendor,
			})

			// Save disk health history
			if p.healthHistoryCallback != nil {
				p.healthHistoryCallback(&internal.HealthHistory{
					Component: "disk",
					ItemID:    disk.Devpath,
					Status:    disk.Smart.Status,
					Details:   fmt.Sprintf(`{"vendor":"%s","model":"%s","size":%d}`, disk.Vendor, disk.Model, disk.Size),
					Timestamp: time.Now().Format(time.RFC3339),
				})
			}
		}
	}

	return allDisks, nil
}

// CephHealth contains Ceph health information
type CephHealth struct {
	Health struct {
		Status string `json:"status"`
	} `json:"health"`
	Timeout int `json:"timeout"`
}

// GetCephHealth fetches Ceph cluster health status
func (p *ProxmoxClient) GetCephHealth() (*internal.PVEEntity, error) {
	data, err := p.request("GET", "/cluster/ceph/status")
	if err != nil {
		return nil, err
	}

	var res CephHealth
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}

	// Save Ceph health history
	if p.healthHistoryCallback != nil {
		p.healthHistoryCallback(&internal.HealthHistory{
			Component: "ceph",
			ItemID:    "cluster",
			Status:    res.Health.Status,
			Details:   fmt.Sprintf(`{"timeout":%d}`, res.Timeout),
			Timestamp: time.Now().Format(time.RFC3339),
		})
	}

	return &internal.PVEEntity{
		ID:        "ceph-cluster",
		Name:      "Ceph Cluster",
		Type:      internal.TypeNode, // Using node type for cluster health
		Status:    res.Health.Status,
		Node:      "cluster",
		Cores:     0,
		MemoryMB:  res.Timeout, // Using MemoryMB field for timeout value
		IPAddress: "",
	}, nil
}

// ClusterStatus contains overall cluster status
type ClusterStatus struct {
	Quorate int `json:"quorate"`
	Members []struct {
		Name   string `json:"name"`
		Online int    `json:"online"`
	} `json:"members"`
}

// GetClusterStatus fetches overall cluster status
func (p *ProxmoxClient) GetClusterStatus() ([]internal.PVEEntity, error) {
	data, err := p.request("GET", "/cluster/status")
	if err != nil {
		return nil, err
	}

	var res ClusterStatus
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}

	var entities []internal.PVEEntity
	for _, member := range res.Members {
		status := "online"
		if member.Online == 0 {
			status = "offline"
		}

		entities = append(entities, internal.PVEEntity{
			ID:        fmt.Sprintf("node-%s", member.Name),
			Name:      member.Name,
			Type:      internal.TypeNode,
			Status:    status,
			Node:      "cluster",
			Cores:     0, // Could be enhanced with actual CPU info
			MemoryMB:  0, // Could be enhanced with actual memory info
			IPAddress: "",
		})
	}

	return entities, nil
}

// SetStorageHistoryCallback sets the callback function for storage history
func (p *ProxmoxClient) SetStorageHistoryCallback(callback func(*internal.StorageHistory)) {
	p.storageHistoryCallback = callback
}

// SetHealthHistoryCallback sets the callback function for health history
func (p *ProxmoxClient) SetHealthHistoryCallback(callback func(*internal.HealthHistory)) {
	p.healthHistoryCallback = callback
}
