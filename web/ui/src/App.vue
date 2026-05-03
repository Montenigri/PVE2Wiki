<template>
  <div class="container">
    <h1>🦊 PVE2Wiki Dashboard</h1>
    <nav>
      <button :class="{ active: currentTab === 'dashboard' }" @click="currentTab = 'dashboard'">Dashboard</button>
      <button :class="{ active: currentTab === 'settings' }" @click="currentTab = 'settings'">Settings</button>
      <button :class="{ active: currentTab === 'templates' }" @click="currentTab = 'templates'">Templates</button>
    </nav>
    <hr />

    <!-- DASHBOARD -->
    <div v-if="currentTab === 'dashboard'">
      <h2>Status Overview</h2>
      <div class="stats-grid">
        <div class="stat-card"><h3>Nodes</h3><p>{{ stats.nodes }}</p></div>
        <div class="stat-card"><h3>VMs</h3><p>{{ stats.vms }}</p></div>
        <div class="stat-card"><h3>LXCs</h3><p>{{ stats.lxcs }}</p></div>
        <div class="stat-card"><h3>Storage</h3><p>{{ stats.storage }}</p></div>
      </div>
      <p><strong>Last Sync:</strong> {{ stats.lastSync }}</p>
      <div class="actions">
        <button 
          @click="triggerSync" 
          class="btn-primary"
          :disabled="isSyncing"
        >
          {{ isSyncing ? 'Verifica in corso...' : 'Scan Now / Init' }}
        </button>
        
        <button 
          @click="triggerForceSync" 
          class="btn-warning"
          :disabled="isSyncing"
          style="margin-left: 10px;"
        >
          {{ isSyncing ? 'Refresh in corso...' : 'Force Refresh All' }}
        </button>
        
        <!-- Log di sincronizzazione -->
        <div v-if="syncLog.length > 0" class="sync-log">
          <h4>Log operazioni:</h4>
          <ul class="log-list">
            <li v-for="(entry, index) in syncLog.slice(-5)" :key="index">{{ entry }}</li>
          </ul>
          <small class="log-tip">Mostrando gli ultimi 5 elementi</small>
        </div>
        
        <span class="status-msg">{{ syncStatus }}</span>
      </div>
    </div>

    <!-- SETTINGS -->
    <div v-if="currentTab === 'settings'" class="settings-form">
      <h2>Configuration</h2>
      
      <fieldset>
        <legend>Proxmox Configuration</legend>
        <label>API URL (e.g. https://10.0.0.1:8006)</label>
        <input v-model="settings.proxmoxUrl" type="url" />

        <label>Token ID (e.g. root@pam!token)</label>
        <input v-model="settings.proxmoxTokenId" type="text" />

        <label>Secret</label>
        <input v-model="settings.proxmoxSecret" type="password" />

        <label style="display:flex;align-items:center;gap:10px;">
          <input type="checkbox" v-model="settings.proxmoxInsecure" style="width:auto;margin:0;" />
          Disable TLS Verification (Insecure, useful for self-signed certs)
        </label>
      </fieldset>

      <fieldset>
        <legend>Wiki.js Configuration</legend>
        <label>GraphQL Endpoint (e.g. https://wiki.com/graphql)</label>
        <input v-model="settings.wikiUrl" type="url" />

        <label>Personal Access Token</label>
        <input v-model="settings.wikiToken" type="password" />

        <label>Base Folder (e.g. pve2wiki)</label>
        <input v-model="settings.baseFolder" type="text" />
      </fieldset>

      <fieldset>
        <legend>System</legend>
        <label>Sync Interval (minutes)</label>
        <input v-model="settings.syncInterval" type="number" min="1" />
      </fieldset>

      <fieldset>
        <legend>Security</legend>
        <label>Web Dashboard Username (Optional)</label>
        <input v-model="settings.authUsername" type="text" />

        <label>Web Dashboard Password (Optional)</label>
        <input v-model="settings.authPassword" type="password" />
        <small style="display:block;color:red;margin-top:5px;">Warning: Setting this will log you out immediately if you refresh.</small>
      </fieldset>

      <button @click="saveSettings" class="btn-primary">Save Settings</button>
      <span class="status-msg">{{ saveStatus }}</span>
    </div>

    <!-- TEMPLATES -->
    <div v-if="currentTab === 'templates'" class="templates-layout">
      <div class="template-selector">
        <select v-model="selectedTemplateType">
          <option value="vm">Virtual Machine (VM)</option>
          <option value="lxc">Linux Container (LXC)</option>
          <option value="node">Proxmox Node</option>
          <option value="storage">Storage / Datastore</option>
        </select>
        <button @click="saveTemplates" class="btn-primary" style="margin-left: 10px;">Save All Templates</button>
        <span class="status-msg">{{ templateStatus }}</span>
      </div>

      <!-- Lista dei tag disponibili -->
      <div v-if="availableTags.length > 0" class="tags-helper">
        <h4>Tag disponibili per {{ selectedTemplateTypeLabel }}:</h4>
        <div class="tags-list">
          <span v-for="tag in availableTags" :key="tag" class="tag-item">
            {{ tag }}
          </span>
        </div>
        <small class="tags-tip">Copia e incolla questi tag nel tuo template</small>
      </div>

      <div class="split-pane">
        <div class="editor-pane">
          <h3>Markdown Editor</h3>
          <textarea v-model="templates[selectedTemplateType]" rows="20"></textarea>
        </div>
        <div class="preview-pane">
          <h3>Live Preview (Dummy Data)</h3>
          <pre class="preview-box">{{ livePreview }}</pre>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'

const currentTab = ref('dashboard')
const syncStatus = ref('')
const saveStatus = ref('')
const templateStatus = ref('')
const selectedTemplateType = ref('vm')

// Nuovi stati per il logging e avanzamento
const isSyncing = ref(false)
const syncLog = ref([])
const syncProgress = ref(0) // 0-100%

const stats = ref({ vms: 0, lxcs: 0, nodes: 0, storage: 0, lastSync: 'never' })

const settings = ref({
  proxmoxUrl: '', proxmoxTokenId: '', proxmoxSecret: '', proxmoxInsecure: false,
  wikiUrl: '', wikiToken: '', baseFolder: 'pve2wiki', syncInterval: 15,
  authUsername: '', authPassword: ''
})

const templates = ref({
  vm: '', lxc: '', node: '', storage: ''
})

// Definizioni dei tag disponibili per ogni tipo di template
const templateTags = {
  vm: [
    '{{.Name}}', '{{.ID}}', '{{.Status}}', '{{.Cores}}', '{{.MaxCores}}',
    '{{.Memory}}', '{{.MaxMemory}}', '{{.Uptime}}', '{{.Tags}}', '{{.Template}}',
    '{{.OS}}', '{{.Disk}}', '{{.Network}}', '{{.CPULoad}}', '{{.MemUsed}}'
  ],
  lxc: [
    '{{.Name}}', '{{.ID}}', '{{.Status}}', '{{.Cores}}', '{{.MaxCores}}',
    '{{.Memory}}', '{{.MaxMemory}}', '{{.Uptime}}', '{{.Tags}}', '{{.Template}}',
    '{{.Hostname}}', '{{.RootFS}}', '{{.Swap}}', '{{.IPAddress}}'
  ],
  node: [
    '{{.Name}}', '{{.ID}}', '{{.Status}}', '{{.Uptime}}', '{{.CPU}}', '{{.MaxCPU}}',
    '{{.Memory}}', '{{.MaxMemory}}', '{{.Disk}}', '{{.LoadAvg}}', '{{.Kernel}}',
    '{{.PVEVersion}}', '{{.SSL}}',
    '{{.HardwareInfo}}', '{{.Networks}}', '{{.PCI}}'
  ],
  storage: [
    '{{.Name}}', '{{.ID}}', '{{.Type}}', '{{.Used}}', '{{.Total}}', '{{.Available}}',
    '{{.UsedPercent}}', '{{.Content}}', '{{.Nodes}}', '{{.Disabled}}', '{{.Shared}}'
  ],
  health: [
    '{{.Component}}', '{{.ItemID}}', '{{.Status}}', '{{.Details}}'
  ]
}

// Computed per ottenere il label del tipo di template selezionato
const selectedTemplateTypeLabel = computed(() => {
  const labels = {
    vm: 'Virtual Machine (VM)',
    lxc: 'Linux Container (LXC)',
    node: 'Proxmox Node',
    storage: 'Storage / Datastore',
    health: 'Health Status'
  }
  return labels[selectedTemplateType.value] || selectedTemplateType.value
})

// Computed per ottenere i tag disponibili basati sul tipo selezionato
const availableTags = computed(() => {
  return templateTags[selectedTemplateType.value] || []
})

const fetchStats = async () => {
  try {
    const res = await fetch('/api/stats')
    stats.value = await res.json()
  } catch (e) { console.error('Failed to fetch stats', e) }
}

const fetchSettings = async () => {
  try {
    const res = await fetch('/api/settings')
    const data = await res.json()
    Object.assign(settings.value, data)
    // defaults
    if (!settings.value.syncInterval) settings.value.syncInterval = 15
    if (!settings.value.baseFolder) settings.value.baseFolder = 'pve2wiki'
  } catch (e) { console.error('Failed to fetch settings', e) }
}

const fetchTemplates = async () => {
  try {
    const res = await fetch('/api/templates')
    const data = await res.json()
    Object.assign(templates.value, data)
  } catch (e) { console.error('Failed to fetch templates', e) }
}

const saveSettings = async () => {
  saveStatus.value = 'Saving...'
  try {
    await fetch('/api/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(settings.value)
    })
    saveStatus.value = 'Saved successfully!'
    setTimeout(() => saveStatus.value = '', 3000)
  } catch (e) { saveStatus.value = 'Error saving settings' }
}

const saveTemplates = async () => {
  templateStatus.value = 'Saving...'
  try {
    await fetch('/api/templates', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(templates.value)
    })
    templateStatus.value = 'Saved successfully!'
    setTimeout(() => templateStatus.value = '', 3000)
  } catch (e) { templateStatus.value = 'Error saving templates' }
}

const triggerSync = async () => {
  isSyncing.value = true
  syncLog.value = ['Starting API verification...']
  
  try {
    // Helper function for fetch with timeout
    const fetchWithTimeout = async (url, options = {}, timeoutMs = 5000) => {
      const controller = new AbortController()
      const id = setTimeout(() => controller.abort(), timeoutMs)
      
      try {
        const response = await fetch(url, {
          ...options,
          signal: controller.signal
        })
        clearTimeout(id)
        return response
      } catch (error) {
        clearTimeout(id)
        if (error.name === 'AbortError') {
          throw new Error(`Request timed out after ${timeoutMs}ms`)
        }
        throw error
      }
    }
    
    // Step 1: Test Proxmox connection
    syncLog.value = [...syncLog.value, 'Checking Proxmox connection...']
    const proxmoxRes = await fetchWithTimeout('/api/test/proxmox')
    const proxmoxData = await proxmoxRes.json()
    
    if (proxmoxRes.status !== 200) {
      throw new Error(proxmoxData.error || 'Proxmox API unreachable')
    }
    syncLog.value = [...syncLog.value, '✅ Proxmox API reachable']
    
    // Step 2: Test Wiki.js connection
    syncLog.value = [...syncLog.value, 'Checking Wiki.js connection...']
    const wikiRes = await fetchWithTimeout('/api/test/wiki')
    const wikiData = await wikiRes.json()
    
    if (wikiRes.status !== 200) {
      throw new Error(wikiData.error || 'Wiki.js API unreachable')
    }
    syncLog.value = [...syncLog.value, '✅ Wiki.js API reachable']
    
    // Step 3: Start actual sync
    syncLog.value = [...syncLog.value, 'Starting synchronization...']
    
    const res = await fetchWithTimeout('/api/sync/now', { method: 'POST' }, 10000) // 10s for sync trigger
    const data = await res.json()
    
    if (data.error) {
      syncLog.value = [...syncLog.value, `ERROR: ${data.error}`]
    } else {
      syncLog.value = [...syncLog.value, 'Synchronization started in background...']
      // Update statistics after a brief delay
      setTimeout(async () => {
        await fetchStats()
        syncLog.value = [...syncLog.value, `Synchronization completed! Last updated: ${new Date().toLocaleTimeString()}`]
      }, 3000)
    }
  } catch (e) {
    syncLog.value = [...syncLog.value, `❌ ERROR: ${String(e)}`]
  } finally {
    isSyncing.value = false
  }
}

const triggerForceSync = async () => {
  if (!confirm('This will rebuild ALL wiki pages. Continue?')) {
    return
  }
  isSyncing.value = true
  syncLog.value = ['Starting force refresh - clearing all sync states...']
  
  try {
    const res = await fetch('/api/sync/force', { method: 'POST' })
    const data = await res.json()
    
    if (data.error) {
      syncLog.value = [...syncLog.value, `ERROR: ${data.error}`]
    } else {
      syncLog.value = [...syncLog.value, 'Force refresh started in background...']
      setTimeout(async () => {
        await fetchStats()
        syncLog.value = [...syncLog.value, `Force refresh completed! Last updated: ${new Date().toLocaleTimeString()}`]
      }, 5000)
    }
  } catch (e) {
    syncLog.value = [...syncLog.value, `❌ ERROR: ${String(e)}`]
  } finally {
    isSyncing.value = false
  }
}

const livePreview = computed(() => {
  let txt = templates.value[selectedTemplateType.value] || ''
  return txt
    .replace(/\{\{\.Name\}\}/g, 'my-demo-resource')
    .replace(/\{\{\.ID\}\}/g, '101')
    .replace(/\{\{\.Status\}\}/g, 'running')
    .replace(/\{\{\.Cores\}\}/g, '4')
    .replace(/\{\{\.MaxCores\}\}/g, '4')
    .replace(/\{\{\.Memory\}\}/g, '4096 MB')
    .replace(/\{\{\.MaxMemory\}\}/g, '4096 MB')
    .replace(/\{\{\.Uptime\}\}/g, '5 days')
    .replace(/\{\{\.Tags\}\}/g, 'production,web')
    .replace(/\{\{\.Template\}\}/g, 'ubuntu-22.04')
    .replace(/\{\{\.OS\}\}/g, 'ubuntu')
    .replace(/\{\{\.Disk\}\}/g, '20 GB')
    .replace(/\{\{\.Network\}\}/g, 'eth0: 192.168.1.100')
    .replace(/\{\{\.CPULoad\}\}/g, '25%')
    .replace(/\{\{\.MemUsed\}\}/g, '2048 MB')
    .replace(/\{\{\.Hostname\}\}/g, 'my-container')
    .replace(/\{\{\.RootFS\}\}/g, 'ext4')
    .replace(/\{\{\.Swap\}\}/g, '512 MB')
    .replace(/\{\{\.IPAddress\}\}/g, '192.168.1.100')
    .replace(/\{\{\.CPU\}\}/g, 'Intel Xeon')
    .replace(/\{\{\.MaxCPU\}\}/g, '8')
    .replace(/\{\{\.Memory\}/g, '32 GB')
    .replace(/\{\{\.MaxMemory\}\}/g, '32 GB')
    .replace(/\{\{\.Disk\}\}/g, '500 GB SSD')
    .replace(/\{\{\.LoadAvg\}\}/g, '1.2')
    .replace(/\{\{\.Kernel\}\}/g, 'Linux 5.15')
    .replace(/\{\{\.PVEVersion\}\}/g, '7.4-1')
    .replace(/\{\{\.SSL\}\}/g, 'valid')
    .replace(/\{\{\.HardwareInfo\}\}/g, 'Network: eth0 (MAC: aa:bb:cc:dd:ee:ff, IP: 192.168.1.100)\nPCI: NVIDIA GeForce RTX 3080 (Vendor: NVIDIA, IOMMU: 1)')
    .replace(/\{\{\.Networks\}\}/g, 'eth0: 192.168.1.100 (MAC: aa:bb:cc:dd:ee:ff)')
    .replace(/\{\{\.PCI\}\}/g, 'NVIDIA GeForce RTX 3080')
    .replace(/\{\{\.Type\}\}/g, 'dir')
    .replace(/\{\{\.Used\}\}/g, '45.2 GB')
    .replace(/\{\{\.Total\}\}/g, '100 GB')
    .replace(/\{\{\.Available\}\}/g, '54.8 GB')
    .replace(/\{\{\.UsedPercent\}\}/g, '45%')
    .replace(/\{\{\.Content\}\}/g, 'images,rootdir')
    .replace(/\{\{\.Nodes\}\}/g, 'node1,node2')
    .replace(/\{\{\.Disabled\}\}/g, 'false')
    .replace(/\{\{\.Shared\}\}/g, 'true')
})

onMounted(() => {
  fetchStats()
  fetchSettings()
  fetchTemplates()
})
</script>

<style scoped>
.container { font-family: sans-serif; max-width: 1000px; margin: 0 auto; padding: 20px; }
nav button { margin-right: 10px; padding: 8px 16px; cursor: pointer; background: #eee; border: 1px solid #ccc; border-radius: 4px; }
nav button.active { background: #007bff; color: white; border-color: #0056b3; }
.stats-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 20px; margin-bottom: 20px; }
.stat-card { background: #f8f9fa; padding: 15px; border-radius: 8px; text-align: center; border: 1px solid #dee2e6; }
.stat-card h3 { margin: 0 0 10px 0; color: #495057; }
.stat-card p { margin: 0; font-size: 24px; font-weight: bold; color: #007bff; }
.btn-primary { background: #28a745; color: white; border: none; padding: 10px 20px; border-radius: 4px; cursor: pointer; font-size: 16px; }
.btn-primary:hover { background: #218838; }
.btn-warning { background: #ffc107; color: black; border: none; padding: 10px 20px; border-radius: 4px; cursor: pointer; font-size: 16px; }
.btn-warning:hover { background: #e0a800; }
.btn-warning:disabled { background: #ccc; cursor: not-allowed; }
.status-msg { margin-left: 15px; color: #666; font-style: italic; }
.settings-form fieldset { margin-bottom: 20px; border: 1px solid #ccc; border-radius: 4px; padding: 15px; }
.settings-form label { display: block; margin-top: 10px; font-weight: bold; }
.settings-form input { width: 100%; max-width: 400px; padding: 8px; margin-top: 5px; border: 1px solid #ccc; border-radius: 4px; box-sizing: border-box; }
.split-pane { display: flex; gap: 20px; margin-top: 20px; }
.editor-pane, .preview-pane { flex: 1; display: flex; flex-direction: column; }
.editor-pane textarea { flex: 1; min-height: 400px; padding: 10px; font-family: monospace; border: 1px solid #ccc; border-radius: 4px; resize: vertical; }
.preview-box { background: #f8f9fa; padding: 15px; border: 1px solid #dee2e6; border-radius: 4px; min-height: 400px; white-space: pre-wrap; }
.template-selector { margin-bottom: 15px; }
.template-selector select { padding: 8px; font-size: 16px; }
.tags-helper { margin: 20px 0; padding: 15px; background-color: #e9ecef; border-radius: 4px; }
.tags-helper h4 { margin-top: 0; color: #495057; }
.tags-list { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 10px; }
.tag-item {
  background: #007bff;
  color: white;
  padding: 4px 8px;
  border-radius: 3px;
  font-size: 0.85em;
  font-family: monospace;
}
.tags-tip { display: block; margin-top: 10px; color: #6c757d; font-style: italic; }
.progress-container {
  margin: 15px 0;
  width: 100%;
}
.progress-bar {
  background-color: #e9ecef;
  border-radius: 4px;
  height: 20px;
  overflow: hidden;
}
.progress-fill {
  background-color: #28a745;
  height: 100%;
  width: 0%;
  transition: width 0.3s ease;
}
.sync-log {
  margin-top: 15px;
  padding: 10px;
  background-color: #f8f9fa;
  border-radius: 4px;
  border-left: 3px solid #007bff;
}
.log-list {
  margin: 5px 0;
  padding-left: 20px;
  font-size: 0.9em;
}
.log-tip {
  color: #6c757d;
  display: block;
  margin-top: 5px;
}
</style>