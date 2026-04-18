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
        <button @click="triggerSync" class="btn-primary">Scan Now / Init</button>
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

const stats = ref({ vms: 0, lxcs: 0, nodes: 0, storage: 0, lastSync: 'never' })

const settings = ref({
  proxmoxUrl: '', proxmoxTokenId: '', proxmoxSecret: '', proxmoxInsecure: false,
  wikiUrl: '', wikiToken: '', baseFolder: 'pve2wiki', syncInterval: 15,
  authUsername: '', authPassword: ''
})

const templates = ref({
  vm: '', lxc: '', node: '', storage: ''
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
  syncStatus.value = 'Sync triggered in background...'
  try {
    const res = await fetch('/api/sync/now', { method: 'POST' })
    const data = await res.json()
    if (data.error) syncStatus.value = `Error: ${data.error}`
    else setTimeout(fetchStats, 2000) // Refresh stats after 2s
  } catch (e) {
    syncStatus.value = 'Error syncing'
  }
}

const livePreview = computed(() => {
  let txt = templates.value[selectedTemplateType.value] || ''
  return txt
    .replace(/\{\{\.Name\}\}/g, 'my-demo-resource')
    .replace(/\{\{\.IPAddress\}\}/g, '192.168.1.100')
    .replace(/\{\{\.Status\}\}/g, 'running')
    .replace(/\{\{\.Cores\}\}/g, '4')
    .replace(/\{\{\.MemoryMB\}\}/g, '4096')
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
</style>
