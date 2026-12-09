<script setup>
import { ref, computed, onMounted } from 'vue'
import { RefreshCw, Wifi, RotateCcw, Trash2, Plus, Search, Wrench, AlertTriangle, X, Cpu } from '@lucide/vue'
import { acsApi } from '../../api/acs.js'
import { list as listPppoeUsers } from '../../api/pppoeUsers.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()
const canWrite = computed(() => auth.role !== 'viewer')
const isSuperadmin = computed(() => auth.role === 'superadmin')

const activeTab = ref('devices')
const loading = ref(true)
const error = ref('')
const successMsg = ref('')

const status = ref({ available: false })
const devices = ref([])
const search = ref('')
const faults = ref([])
const configData = ref({ presets: [], provisions: [], virtual_parameters: [], files: [] })
const pppoeUsers = ref([])
const tenants = ref([])

// Selected device detail modal
const selectedDevice = ref(null)
const paramFilter = ref('')
const wifiForm = ref({ ssid: '', password: '', wlan_index: 1 })
const pppoeForm = ref({ username: '', password: '' })
const tagInput = ref('')

// Claim modal
const showClaimModal = ref(false)
const claimForm = ref({ tenant_id: '', serial: '' })

function flash(msg) {
  successMsg.value = msg
  setTimeout(() => { successMsg.value = '' }, 4000)
}

async function loadAll() {
  loading.value = true
  error.value = ''
  try {
    status.value = await acsApi.status()
    if (status.value.available) {
      const res = await acsApi.listDevices(search.value)
      devices.value = res.items || []
    }
    if (isSuperadmin.value) {
      tenants.value = await listTenants()
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function setupDefaults() {
  try {
    const res = await acsApi.setupDefaults()
    flash(`Konfigurasi awal GenieACS terpasang (${res.installed?.length || 0} item)`)
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function loadFaults() {
  try {
    faults.value = (await acsApi.listFaults()) || []
  } catch (e) {
    error.value = e.message
  }
}

async function loadConfig() {
  try {
    configData.value = await acsApi.listConfig()
  } catch (e) {
    error.value = e.message
  }
}

function switchTab(tab) {
  activeTab.value = tab
  if (tab === 'faults') loadFaults()
  else if (tab === 'config') loadConfig()
}

async function openDevice(d) {
  error.value = ''
  try {
    const [detail, ppp] = await Promise.all([
      acsApi.getDevice(d.id),
      pppoeUsers.value.length ? Promise.resolve(pppoeUsers.value) : listPppoeUsers(),
    ])
    selectedDevice.value = detail
    pppoeUsers.value = Array.isArray(ppp) ? ppp : (ppp?.items || [])
    wifiForm.value = {
      ssid: detail.summary?.wlans?.[0]?.ssid || '',
      password: '',
      wlan_index: 1,
    }
    pppoeForm.value = {
      username: detail.summary?.pppoe_username || '',
      password: '',
    }
    paramFilter.value = ''
  } catch (e) {
    error.value = e.message
  }
}

const filteredParams = computed(() => {
  if (!selectedDevice.value?.params) return []
  const q = paramFilter.value.toLowerCase().trim()
  const list = selectedDevice.value.params.filter(p => !p.object)
  if (!q) return list.slice(0, 150)
  return list.filter(p => p.path.toLowerCase().includes(q) || String(p.value ?? '').toLowerCase().includes(q)).slice(0, 150)
})

async function pushAction(action, extra = {}) {
  if (!selectedDevice.value) return
  if (action === 'factory_reset' && !confirm('Yakin factory reset perangkat ini?')) return
  try {
    const res = await acsApi.pushAction(selectedDevice.value.summary.id, { action, ...extra })
    flash(res.done ? `Perintah ${action} berhasil dijalankan` : `Perintah ${action} masuk antrean (${res.reason || 'menunggu inform'})`)
    await openDevice(selectedDevice.value.summary)
  } catch (e) {
    error.value = e.message
  }
}

async function addTag() {
  if (!tagInput.value.trim()) return
  try {
    await acsApi.addTag(selectedDevice.value.summary.id, tagInput.value.trim())
    tagInput.value = ''
    await openDevice(selectedDevice.value.summary)
  } catch (e) {
    error.value = e.message
  }
}

async function removeTag(tag) {
  try {
    await acsApi.removeTag(selectedDevice.value.summary.id, tag)
    await openDevice(selectedDevice.value.summary)
  } catch (e) {
    error.value = e.message
  }
}

async function submitClaim() {
  try {
    const payload = { serial: claimForm.value.serial.trim() }
    if (claimForm.value.tenant_id) payload.tenant_id = Number(claimForm.value.tenant_id)
    await acsApi.claimDevice(payload)
    showClaimModal.value = false
    claimForm.value.serial = ''
    flash('Perangkat berhasil diklaim ke tenant')
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function deleteDevice(d) {
  if (!confirm(`Hapus perangkat ${d.serial || d.id} dari GenieACS?`)) return
  try {
    await acsApi.deleteDevice(d.id)
    if (selectedDevice.value?.summary?.id === d.id) selectedDevice.value = null
    flash('Perangkat dihapus dari GenieACS')
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function deleteFault(id) {
  try {
    await acsApi.deleteFault(id)
    await loadFaults()
  } catch (e) {
    error.value = e.message
  }
}

function onSelectPppoeUser(username) {
  const u = pppoeUsers.value.find(x => x.username === username)
  if (u) {
    pppoeForm.value.username = u.username
    if (u.password) pppoeForm.value.password = u.password
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">ACS TR-069 (GenieACS)</h1>
        <p class="text-xs text-zinc-500 mt-0.5">Manajemen jarak jauh ONT &amp; Router pelanggan (WiFi, PPPoE, Reboot, Parameter)</p>
      </div>
      <div class="flex items-center gap-2">
        <button @click="loadAll" class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md border border-zinc-200 bg-white text-xs font-medium text-zinc-700 hover:bg-zinc-50 transition-colors cursor-pointer">
          <RefreshCw class="w-3.5 h-3.5" /> Refresh
        </button>
        <button v-if="canWrite && status.available" @click="showClaimModal = true" class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium transition-colors cursor-pointer">
          <Plus class="w-3.5 h-3.5" /> Klaim Serial ONT
        </button>
      </div>
    </div>

    <!-- ACS Status Banner -->
    <div v-if="!status.available && !loading" class="p-3.5 rounded-lg bg-amber-50 border border-amber-200 text-amber-800 text-xs">
      <b>GenieACS belum terhubung:</b> {{ status.error || 'Pastikan container genieacs & genieacs-mongo berjalan.' }}
    </div>
    <div v-else-if="status.available && status.missing_defaults?.length && isSuperadmin" class="p-3.5 rounded-lg bg-zinc-100 border border-zinc-200 flex items-center justify-between gap-4 text-xs text-zinc-800">
      <div>Konfigurasi awal GenieACS (bootstrap/inform/default) belum terpasang.</div>
      <button @click="setupDefaults" class="px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] text-[var(--btn-primary-text)] font-medium cursor-pointer">Pasang Konfigurasi Awal</button>
    </div>

    <div v-if="error" class="p-3 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-xs">{{ error }}</div>
    <div v-if="successMsg" class="p-3 rounded-lg bg-emerald-50 border border-emerald-200 text-emerald-700 text-xs">{{ successMsg }}</div>

    <!-- Tabs -->
    <div class="flex gap-1 border-b border-slate-200">
      <button @click="switchTab('devices')" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'devices' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        Perangkat ({{ devices.length }})
      </button>
      <button @click="switchTab('faults')" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'faults' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        Faults
      </button>
      <button v-if="isSuperadmin" @click="switchTab('config')" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'config' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        Konfigurasi GenieACS
      </button>
    </div>

    <!-- TAB: Devices -->
    <div v-if="activeTab === 'devices'" class="space-y-4">
      <div class="flex gap-2 bg-white p-3 rounded-lg border border-zinc-200">
        <input v-model="search" @keyup.enter="loadAll" type="text" placeholder="Cari Serial Number, PPPoE, IP, atau Model..." class="flex-1 h-8 border border-zinc-200 rounded-md px-3 text-xs bg-zinc-50 focus:bg-white outline-none focus:border-[var(--color-onebit-primary)]" />
        <button @click="loadAll" class="inline-flex items-center gap-1.5 px-3.5 h-8 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium cursor-pointer">
          <Search class="w-3.5 h-3.5" /> Cari
        </button>
      </div>

      <div class="bg-white rounded-lg border border-zinc-200 overflow-x-auto">
        <table class="w-full text-[13px] text-left">
          <thead class="bg-zinc-50 text-zinc-500 text-xs font-medium border-b border-zinc-200">
            <tr>
              <th class="px-4 py-2.5">Serial / Model</th>
              <th class="px-4 py-2.5">PPPoE</th>
              <th class="px-4 py-2.5">IP &amp; Optik (Rx)</th>
              <th class="px-4 py-2.5">SSID</th>
              <th class="px-4 py-2.5">Status</th>
              <th class="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-zinc-100">
            <tr v-if="!devices.length && !loading">
              <td colspan="6" class="px-4 py-8 text-center text-xs text-zinc-400">Belum ada perangkat ACS untuk tenant ini.</td>
            </tr>
            <tr v-for="d in devices" :key="d.id" class="hover:bg-zinc-50 transition-colors cursor-pointer" @click="openDevice(d)">
              <td class="px-4 py-2.5">
                <div class="font-mono text-xs font-semibold text-zinc-900">{{ d.serial || d.id }}</div>
                <div class="text-[11px] text-zinc-500">{{ d.manufacturer }} {{ d.product_class }}</div>
              </td>
              <td class="px-4 py-2.5 font-mono text-xs text-zinc-700">{{ d.pppoe_username || '-' }}</td>
              <td class="px-4 py-2.5 font-mono text-xs tabular-nums">
                <div>{{ d.ip || '-' }}</div>
                <div v-if="d.rx_power" class="text-[11px] text-zinc-500">Rx: {{ d.rx_power }} dBm</div>
              </td>
              <td class="px-4 py-2.5 text-xs">{{ d.wlans?.[0]?.ssid || '-' }}</td>
              <td class="px-4 py-2.5">
                <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium" :class="d.online ? 'bg-emerald-500/10 text-emerald-700 border border-emerald-500/20' : 'bg-zinc-100 text-zinc-500'">
                  <span class="w-1.5 h-1.5 rounded-full" :class="d.online ? 'bg-emerald-500' : 'bg-zinc-400'"></span>
                  {{ d.online ? 'Online' : 'Offline' }}
                </span>
              </td>
              <td class="px-4 py-2.5 text-right" @click.stop>
                <button @click="openDevice(d)" class="text-xs font-medium text-[#0077B6] dark:text-[#009CDC] hover:underline mr-3 cursor-pointer">Kelola</button>
                <button v-if="canWrite" @click="deleteDevice(d)" class="text-xs font-medium text-rose-600 hover:underline cursor-pointer">Hapus</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- TAB: Faults -->
    <div v-if="activeTab === 'faults'" class="bg-white rounded-xl border border-slate-200 overflow-x-auto">
      <table class="w-full text-xs text-left">
        <thead class="bg-slate-50 border-b">
          <tr><th class="px-4 py-2.5">Device</th><th class="px-4 py-2.5">Code</th><th class="px-4 py-2.5">Message</th><th class="px-4 py-2.5 text-right">Aksi</th></tr>
        </thead>
        <tbody class="divide-y">
          <tr v-if="!faults.length"><td colspan="4" class="px-4 py-8 text-center text-slate-400">Tidak ada fault.</td></tr>
          <tr v-for="f in faults" :key="f._id">
            <td class="px-4 py-2 font-mono">{{ f.device }}</td>
            <td class="px-4 py-2 font-semibold text-red-600">{{ f.faultCode }}</td>
            <td class="px-4 py-2">{{ f.faultString || f.message }}</td>
            <td class="px-4 py-2 text-right">
              <button v-if="canWrite" @click="deleteFault(f._id)" class="text-red-600 hover:underline">Hapus</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- TAB: Config (Superadmin) -->
    <div v-if="activeTab === 'config' && isSuperadmin" class="grid md:grid-cols-2 gap-4">
      <div class="bg-white rounded-xl border p-4 space-y-2">
        <h3 class="font-bold text-sm">Presets ({{ configData.presets?.length || 0 }})</h3>
        <pre class="text-xs bg-slate-50 p-3 rounded overflow-x-auto max-h-64">{{ JSON.stringify(configData.presets, null, 2) }}</pre>
      </div>
      <div class="bg-white rounded-xl border p-4 space-y-2">
        <h3 class="font-bold text-sm">Provisions ({{ configData.provisions?.length || 0 }})</h3>
        <pre class="text-xs bg-slate-50 p-3 rounded overflow-x-auto max-h-64">{{ JSON.stringify(configData.provisions, null, 2) }}</pre>
      </div>
    </div>

    <!-- Device Detail Modal -->
    <div v-if="selectedDevice" class="fixed inset-0 z-50 bg-black/50 flex items-center justify-center p-4 overflow-y-auto">
      <div class="bg-white rounded-xl max-w-4xl w-full p-6 space-y-5 max-h-[90vh] overflow-y-auto">
        <div class="flex items-center justify-between border-b pb-3">
          <div>
            <h3 class="text-lg font-bold">{{ selectedDevice.summary.manufacturer }} {{ selectedDevice.summary.product_class }} — {{ selectedDevice.summary.serial }}</h3>
            <div class="text-xs text-slate-500">
              ID: <span class="font-mono">{{ selectedDevice.summary.id }}</span> |
              Firmware: <b>{{ selectedDevice.summary.software_version || '-' }}</b> |
              IP: <b>{{ selectedDevice.summary.ip || '-' }}</b>
            </div>
          </div>
          <button @click="selectedDevice = null" class="p-1.5 rounded hover:bg-slate-100"><X class="w-5 h-5" /></button>
        </div>

        <!-- Quick Actions -->
        <div v-if="canWrite" class="flex flex-wrap gap-2">
          <button @click="pushAction('refresh')" class="px-3 py-1.5 rounded-lg border text-xs font-semibold hover:bg-slate-50">Refresh Parameter</button>
          <button @click="pushAction('reboot')" class="px-3 py-1.5 rounded-lg bg-amber-500 text-white text-xs font-semibold hover:bg-amber-600">Reboot</button>
          <button @click="pushAction('factory_reset')" class="px-3 py-1.5 rounded-lg bg-red-600 text-white text-xs font-semibold hover:bg-red-700">Factory Reset</button>
        </div>

        <!-- WiFi & PPPoE Forms -->
        <div v-if="canWrite" class="grid md:grid-cols-2 gap-4">
          <div class="border rounded-xl p-4 space-y-3">
            <h4 class="font-bold text-sm flex items-center gap-1.5"><Wifi class="w-4 h-4 text-blue-600" /> Ubah WiFi</h4>
            <input v-model="wifiForm.ssid" type="text" placeholder="SSID baru" class="w-full border rounded-lg px-3 py-2 text-sm" />
            <input v-model="wifiForm.password" type="text" placeholder="Password WiFi baru (min 8 char)" class="w-full border rounded-lg px-3 py-2 text-sm" />
            <button @click="pushAction('wifi', wifiForm)" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-xs font-semibold">Simpan WiFi</button>
          </div>
          <div class="border rounded-xl p-4 space-y-3">
            <h4 class="font-bold text-sm flex items-center gap-1.5"><Cpu class="w-4 h-4 text-emerald-600" /> Ubah PPPoE</h4>
            <select @change="onSelectPppoeUser($event.target.value)" class="w-full border rounded-lg px-3 py-2 text-xs">
              <option value="">-- Pilih dari Pelanggan PPPoE --</option>
              <option v-for="u in pppoeUsers" :key="u.id" :value="u.username">{{ u.username }} ({{ u.fullName || '-' }})</option>
            </select>
            <div class="grid grid-cols-2 gap-2">
              <input v-model="pppoeForm.username" type="text" placeholder="Username PPPoE" class="border rounded-lg px-3 py-2 text-sm" />
              <input v-model="pppoeForm.password" type="text" placeholder="Password PPPoE" class="border rounded-lg px-3 py-2 text-sm" />
            </div>
            <button @click="pushAction('pppoe', pppoeForm)" class="px-4 py-2 rounded-lg bg-emerald-600 text-white text-xs font-semibold">Simpan PPPoE</button>
          </div>
        </div>

        <!-- Tags -->
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="font-semibold text-slate-600">Tags:</span>
          <span v-for="t in selectedDevice.summary.tags" :key="t" class="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-slate-100">
            {{ t }}
            <button v-if="canWrite" @click="removeTag(t)" class="text-red-500 font-bold">×</button>
          </span>
          <div v-if="canWrite" class="inline-flex gap-1">
            <input v-model="tagInput" @keyup.enter="addTag" type="text" placeholder="Tag baru" class="border rounded px-2 py-0.5 text-xs" />
            <button @click="addTag" class="px-2 py-0.5 rounded bg-slate-800 text-white">+</button>
          </div>
        </div>

        <!-- Parameters -->
        <div class="space-y-2">
          <div class="flex items-center justify-between">
            <h4 class="font-bold text-sm">Parameter TR-069</h4>
            <input v-model="paramFilter" type="text" placeholder="Filter path/nilai..." class="border rounded-lg px-3 py-1 text-xs w-64" />
          </div>
          <div class="border rounded-lg max-h-64 overflow-y-auto">
            <table class="w-full text-xs text-left">
              <thead class="bg-slate-50 sticky top-0 border-b">
                <tr><th class="px-3 py-2">Path</th><th class="px-3 py-2">Value</th></tr>
              </thead>
              <tbody class="divide-y">
                <tr v-for="p in filteredParams" :key="p.path">
                  <td class="px-3 py-1.5 font-mono text-slate-700">{{ p.path }}</td>
                  <td class="px-3 py-1.5 font-mono text-blue-700 break-all">{{ p.value }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>

    <!-- Claim Modal -->
    <div v-if="showClaimModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">Klaim Perangkat ACS ke Tenant</h3>
        <div class="space-y-3 text-sm">
          <div v-if="isSuperadmin">
            <label class="block font-medium mb-1">Tenant</label>
            <select v-model="claimForm.tenant_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="t in tenants" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Serial Number ONT</label>
            <input v-model="claimForm.serial" type="text" placeholder="contoh: ZTEGC1234567" class="w-full border rounded-lg px-3 py-2" />
          </div>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showClaimModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitClaim" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Klaim</button>
        </div>
      </div>
    </div>
  </div>
</template>
