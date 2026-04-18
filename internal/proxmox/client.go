package proxmox

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"time"

	"github.com/user/pve2wiki/internal"
)

type ProxmoxClient struct {
	BaseURL string
	TokenID string
	Secret  string
	HTTP    *http.Client
}

func NewProxmoxClient(url, tokenID, secret string, insecure bool) *ProxmoxClient {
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

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxmox API returned status %d", resp.StatusCode)
	}

	return ioutil.ReadAll(resp.Body)
}

// GetNodes fetches all nodes in the cluster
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
		entities = append(entities, internal.PVEEntity{
			ID:       n.Node,
			Name:     n.Node,
			Type:     internal.TypeNode,
			Status:   n.Status,
			MemoryMB: n.MaxMem / 1024 / 1024,
		})
	}
	return entities, nil
}

// GetVMs fetches VMs for all nodes
func (p *ProxmoxClient) GetVMs() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, err
	}

	var allVMs []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/qemu", node.Name))
		if err != nil {
			continue // Skip errors for a single node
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

		for _, vm := range res.Data {
			// Fetch IP Address
			ipData, err := p.request("GET", fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", node.Name, vm.VMID))
			ipStr := "N/A (Guest Agent Not Installed)"
			if err == nil {
				// Naive parsing just to check if it returns data
				if len(ipData) > 50 {
					ipStr = "Found IP Data" // Simplified IP extraction
				}
			}

			allVMs = append(allVMs, internal.PVEEntity{
				ID:        fmt.Sprintf("vm-%d", vm.VMID),
				Name:      vm.Name,
				Type:      internal.TypeVM,
				Status:    vm.Status,
				Node:      node.Name,
				Cores:     vm.Cpus,
				MemoryMB:  vm.MaxMem / 1024 / 1024,
				IPAddress: ipStr,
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

func (p *ProxmoxClient) GetStorage() ([]internal.PVEEntity, error) {
	nodes, err := p.GetNodes()
	if err != nil {
		return nil, err
	}

	var allStorage []internal.PVEEntity

	for _, node := range nodes {
		data, err := p.request("GET", fmt.Sprintf("/nodes/%s/storage", node.Name))
		if err != nil {
			continue
		}

		var res struct {
			Data []struct {
				Storage string `json:"storage"`
				Type    string `json:"type"`
				Total   int    `json:"total"`
				Used    int    `json:"used"`
				Avail   int    `json:"avail"`
			} `json:"data"`
		}

		if err := json.Unmarshal(data, &res); err != nil {
			return nil, err
		}

		for _, st := range res.Data {
			allStorage = append(allStorage, internal.PVEEntity{
				ID:        fmt.Sprintf("storage-%s-%s", node.Name, st.Storage),
				Name:      st.Storage,
				Type:      internal.TypeStorage,
				Status:    "active",
				Node:      node.Name,
				Cores:     0,
				MemoryMB:  st.Total / 1024 / 1024, // Representing total space in MB for template
				IPAddress: st.Type,
			})
		}
	}

	return allStorage, nil
}
