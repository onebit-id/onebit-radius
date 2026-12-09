<script setup>
import { ref, computed, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { Plus, RefreshCw, Terminal, Trash2, Activity, Zap, MapPin, Edit2, X } from '@lucide/vue'
import { Terminal as XTerm } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { oltApi } from '../../api/olt.js'
import { list as listPppoeUsers } from '../../api/pppoeUsers.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'
import MapPinPicker from '../../components/map/MapPinPicker.vue'

const auth = useAuthStore()
const canWrite = computed(() => auth.role !== 'viewer')
const isSuperadmin = computed(() => auth.role === 'superadmin')

const activeTab = ref('olts')
const loading = ref(true)
const error = ref('')
const successMsg = ref('')

const olts = ref([])
const templates = ref([])
const hierarchy = ref([])
const tenants = ref([])
const pppoeUsers = ref([])

// ONU list state
const onus = ref([])
const onuCounts = ref({})
const onuTotal = ref(0)
const onuFilter = ref({ olt_id: '', status: '', search: '', page: 1, page_size: 50 })

// Illegal ONUs & Activation
const illegalOnus = ref([])
const activations = ref([])
const oltProfiles = ref([])
const showActivateModal = ref(false)
const activateForm = ref({
  olt_id: null, olt_name: '', pon_port: '', serial: '', onu_id: 0,
  line_profile: 1, service_profile: 1, description: '', pppoe_username: '', pppoe_password: '', save_config: false
})

// SNMP
const snmpList = ref([])
const expandedSnmpOlt = ref(null)
const snmpIfaces = ref([])

// Cleanup
const cleanupDays = ref(20)
const cleanupCandidates = ref([])
const selectedCleanup = ref([])
const cleanupJob = ref(null)
const cleanupLogs = ref([])

// OLT Modal
const showOltModal = ref(false)
const oltForm = ref({
  id: null, tenant_id: '', name: '', vendor: 'raisecom', ip: '', telnet_port: 23,
  username: '', password: '', snmp_community: '', pop_id: ''
})

// Hierarchy form
const newNode = ref({ level: 'regions', parent_id: '', name: '', tenant_id: '', lat: null, lng: null })
const popPinModal = ref({ show: false, pop: null, lat: null, lng: null })

// Web Terminal
const terminalOlt = ref(null)
const terminalEl = ref(null)
let term = null
let fitAddon = null
let ws = null

function flash(msg) {
  successMsg.value = msg
  setTimeout(() => { successMsg.value = '' }, 4000)
}

const allPops = computed(() => {
  const out = []
  for (const r of hierarchy.value) {
    for (const c of r.cities || []) {
      for (const p of c.pops || []) {
        out.push({ id: p.id, label: `${r.name} / ${c.name} / ${p.name}` })
      }
    }
  }
  return out
})

async function loadCore() {
  loading.value = true
  error.value = ''
  try {
    const [o, t, h] = await Promise.all([
      oltApi.listOLTs(),
      oltApi.listTemplates(),
      oltApi.getHierarchy(),
    ])
    olts.value = o || []
    templates.value = t || []
    hierarchy.value = h || []
    if (isSuperadmin.value) {
      tenants.value = await listTenants()
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function loadOnus() {
  try {
    const res = await oltApi.listONUs(onuFilter.value)
    onus.value = res.items || []
    onuCounts.value = res.counts || {}
    onuTotal.value = res.total || 0
  } catch (e) {
    error.value = e.message
  }
}

async function loadIllegal() {
  try {
    const [ill, acts, ppp] = await Promise.all([
      oltApi.listIllegalONUs(),
      oltApi.listActivations(),
      listPppoeUsers(),
    ])
    illegalOnus.value = ill || []
    activations.value = acts || []
    pppoeUsers.value = Array.isArray(ppp) ? ppp : (ppp?.items || [])
  } catch (e) {
    error.value = e.message
  }
}

async function loadSnmp() {
  try {
    snmpList.value = (await oltApi.listSNMP()) || []
  } catch (e) {
    error.value = e.message
  }
}

async function toggleSnmpIfaces(oltId) {
  if (expandedSnmpOlt.value === oltId) {
    expandedSnmpOlt.value = null
    return
  }
  expandedSnmpOlt.value = oltId
  snmpIfaces.value = (await oltApi.listSNMPInterfaces(oltId)) || []
}

async function loadCleanup() {
  try {
    const [cands, job, logs] = await Promise.all([
      oltApi.cleanupCandidates(cleanupDays.value),
      oltApi.latestCleanupJob(),
      oltApi.cleanupLogs(),
    ])
    cleanupCandidates.value = cands || []
    cleanupJob.value = job
    cleanupLogs.value = logs || []
    selectedCleanup.value = []
  } catch (e) {
    error.value = e.message
  }
}

function switchTab(tab) {
  activeTab.value = tab
  if (tab === 'onus') loadOnus()
  else if (tab === 'illegal') loadIllegal()
  else if (tab === 'snmp') loadSnmp()
  else if (tab === 'cleanup') loadCleanup()
}

function openOltModal(o = null) {
  if (o) {
    oltForm.value = {
      id: o.id, tenant_id: o.tenant_id, name: o.name, vendor: o.vendor,
      ip: o.ip, telnet_port: o.telnet_port, username: o.username, password: '',
      snmp_community: '', pop_id: o.pop_id || ''
    }
  } else {
    oltForm.value = {
      id: null, tenant_id: tenants.value[0]?.id || '', name: '',
      vendor: templates.value[0]?.slug || 'raisecom', ip: '', telnet_port: 23,
      username: '', password: '', snmp_community: '', pop_id: ''
    }
  }
  showOltModal.value = true
}

async function submitOlt() {
  error.value = ''
  try {
    const payload = {
      ...oltForm.value,
      telnet_port: Number(oltForm.value.telnet_port) || 23,
      pop_id: oltForm.value.pop_id ? Number(oltForm.value.pop_id) : null,
    }
    if (payload.tenant_id) payload.tenant_id = Number(payload.tenant_id)
    else delete payload.tenant_id

    if (payload.id) {
      await oltApi.updateOLT(payload.id, payload)
      flash('OLT diperbarui')
    } else {
      await oltApi.createOLT(payload)
      flash('OLT ditambahkan & polling dijadwalkan')
    }
    showOltModal.value = false
    await loadCore()
  } catch (e) {
    error.value = e.message
  }
}

async function pollNow(o) {
  try {
    await oltApi.pollOLT(o.id)
    flash(`Polling untuk ${o.name} masuk antrean worker`)
  } catch (e) {
    error.value = e.message
  }
}

async function syncProfiles(o) {
  try {
    await oltApi.syncProfiles(o.id)
    flash(`Sinkronisasi profil ${o.name} masuk antrean worker`)
  } catch (e) {
    error.value = e.message
  }
}

async function deleteOlt(o) {
  if (!confirm(`Hapus OLT "${o.name}"?`)) return
  try {
    await oltApi.deleteOLT(o.id)
    flash('OLT dihapus')
    await loadCore()
  } catch (e) {
    error.value = e.message
  }
}

async function openActivate(ill) {
  activateForm.value = {
    olt_id: ill.olt_id, olt_name: ill.olt_name, pon_port: ill.pon_port,
    serial: ill.serial, onu_id: 0, line_profile: 1, service_profile: 1,
    description: '', pppoe_username: '', pppoe_password: '', save_config: false
  }
  try {
    const res = await oltApi.listProfiles(ill.olt_id)
    oltProfiles.value = res.profiles || []
    const lines = oltProfiles.value.filter(p => p.kind === 'line')
    const svcs = oltProfiles.value.filter(p => p.kind === 'service')
    if (lines.length) activateForm.value.line_profile = lines[0].id
    if (svcs.length) activateForm.value.service_profile = svcs[0].id
  } catch {
    oltProfiles.value = []
  }
  showActivateModal.value = true
}

function onSelectPppoeUser(username) {
  const u = pppoeUsers.value.find(x => x.username === username)
  if (u) {
    activateForm.value.pppoe_username = u.username
    if (u.password) activateForm.value.pppoe_password = u.password
    if (!activateForm.value.description && u.fullName) activateForm.value.description = u.fullName
  }
}

async function submitActivate() {
  try {
    await oltApi.activateONU(activateForm.value.olt_id, {
      ...activateForm.value,
      onu_id: Number(activateForm.value.onu_id) || 0,
      line_profile: Number(activateForm.value.line_profile),
      service_profile: Number(activateForm.value.service_profile),
    })
    showActivateModal.value = false
    flash('Aktivasi ONU masuk antrean worker')
    await loadIllegal()
  } catch (e) {
    error.value = e.message
  }
}

function toggleCleanupItem(u) {
  const idx = selectedCleanup.value.findIndex(x => x.olt_id === u.olt_id && x.pon_port === u.pon_port && x.onu_id === u.onu_id)
  if (idx >= 0) selectedCleanup.value.splice(idx, 1)
  else selectedCleanup.value.push({ olt_id: u.olt_id, pon_port: u.pon_port, onu_id: u.onu_id })
}

async function runCleanup() {
  if (!selectedCleanup.value.length) return
  if (!confirm(`Hapus ${selectedCleanup.value.length} ONU terpilih dari konfigurasi OLT?`)) return
  try {
    await oltApi.runCleanup(selectedCleanup.value)
    flash('Job cleanup ONU dijalankan oleh worker')
    await loadCleanup()
  } catch (e) {
    error.value = e.message
  }
}

async function addHierarchyNode() {
  if (!newNode.value.name.trim()) return
  try {
    const payload = { name: newNode.value.name.trim() }
    if (newNode.value.level !== 'regions') payload.parent_id = Number(newNode.value.parent_id)
    else if (newNode.value.tenant_id) payload.tenant_id = Number(newNode.value.tenant_id)
    if (newNode.value.level === 'pops' && typeof newNode.value.lat === 'number' && typeof newNode.value.lng === 'number') {
      payload.lat = newNode.value.lat
      payload.lng = newNode.value.lng
    }
    await oltApi.createHierarchyNode(newNode.value.level, payload)
    newNode.value.name = ''
    newNode.value.lat = null
    newNode.value.lng = null
    await loadCore()
  } catch (e) {
    error.value = e.message
  }
}

function openPopPin(p) {
  popPinModal.value = {
    show: true,
    pop: p,
    lat: typeof p.lat === 'number' ? p.lat : null,
    lng: typeof p.lng === 'number' ? p.lng : null,
  }
}

async function savePopPin() {
  if (!popPinModal.value.pop) return
  try {
    await oltApi.updateHierarchyNodeCoords('pops', popPinModal.value.pop.id, {
      lat: popPinModal.value.lat,
      lng: popPinModal.value.lng,
    })
    popPinModal.value.show = false
    flash('Koordinat POP disimpan')
    await loadCore()
  } catch (e) {
    error.value = e.message
  }
}

async function deleteHierarchyNode(level, id) {
  if (!confirm('Hapus node lokasi ini?')) return
  try {
    await oltApi.deleteHierarchyNode(level, id)
    await loadCore()
  } catch (e) {
    error.value = e.message
  }
}

// Web Terminal
async function openTerminal(o) {
  terminalOlt.value = o
  await nextTick()
  term = new XTerm({ cursorBlink: true, fontSize: 13, theme: { background: '#0f172a' } })
  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(terminalEl.value)
  fitAddon.fit()

  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = localStorage.getItem('radius_token') || ''
  ws = new WebSocket(`${proto}//${location.host}/api/olts/${o.id}/terminal?token=${encodeURIComponent(token)}&cols=${term.cols}&rows=${term.rows}`)
  ws.binaryType = 'arraybuffer'
  ws.onmessage = (ev) => {
    if (ev.data instanceof ArrayBuffer) term.write(new Uint8Array(ev.data))
    else term.write(ev.data)
  }
  ws.onclose = () => term?.write('\r\n\x1b[33m[Koneksi ditutup]\x1b[0m\r\n')
  term.onData((data) => {
    if (ws?.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'input', data }))
    }
  })
}

function closeTerminal() {
  ws?.close()
  term?.dispose()
  ws = null
  term = null
  terminalOlt.value = null
}

function formatBps(bps) {
  if (bps == null) return '-'
  if (bps >= 1e9) return (bps / 1e9).toFixed(2) + ' Gbps'
  if (bps >= 1e6) return (bps / 1e6).toFixed(2) + ' Mbps'
  if (bps >= 1e3) return (bps / 1e3).toFixed(1) + ' Kbps'
  return bps.toFixed(0) + ' bps'
}

onMounted(loadCore)
onBeforeUnmount(closeTerminal)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">Manajemen OLT &amp; FTTx</h1>
        <p class="text-xs text-zinc-500 mt-0.5">Monitoring OLT, ONU, SNMP, Web Terminal, dan aktivasi ONU ilegal</p>
      </div>
      <div class="flex items-center gap-2">
        <button @click="loadCore" class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md border border-zinc-200 bg-white text-xs font-medium text-zinc-700 hover:bg-zinc-50 transition-colors cursor-pointer">
          <RefreshCw class="w-3.5 h-3.5" /> Refresh
        </button>
        <button v-if="canWrite && activeTab === 'olts'" @click="openOltModal()" class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium transition-colors cursor-pointer">
          <Plus class="w-3.5 h-3.5" /> Tambah OLT
        </button>
      </div>
    </div>

    <div v-if="error" class="p-3 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-xs">{{ error }}</div>
    <div v-if="successMsg" class="p-3 rounded-lg bg-emerald-50 border border-emerald-200 text-emerald-700 text-xs">{{ successMsg }}</div>

    <!-- Tabs -->
    <div class="flex flex-wrap gap-1 border-b border-slate-200">
      <button v-for="t in [
        { id: 'olts', label: `OLT (${olts.length})` },
        { id: 'onus', label: 'ONU Monitor' },
        { id: 'illegal', label: 'ONU Ilegal & Aktivasi' },
        { id: 'snmp', label: 'SNMP Monitor' },
        { id: 'cleanup', label: 'Cleanup ONU' },
        { id: 'hierarchy', label: 'Lokasi (POP)' },
      ]" :key="t.id" @click="switchTab(t.id)"
        class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer"
        :class="activeTab === t.id ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        {{ t.label }}
      </button>
    </div>

    <!-- TAB: OLTs -->
    <div v-if="activeTab === 'olts'" class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <table class="w-full text-[13px] text-left">
        <thead class="bg-zinc-50 text-zinc-500 text-xs font-medium border-b border-zinc-200">
          <tr>
            <th class="px-4 py-2.5">Nama OLT</th>
            <th class="px-4 py-2.5">Vendor &amp; IP</th>
            <th class="px-4 py-2.5">ONU (On / Off / Unk)</th>
            <th class="px-4 py-2.5">Polling Terakhir</th>
            <th class="px-4 py-2.5 text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-zinc-100">
          <tr v-if="!olts.length && !loading">
            <td colspan="5" class="px-4 py-8 text-center text-xs text-zinc-400">Belum ada OLT terdaftar.</td>
          </tr>
          <tr v-for="o in olts" :key="o.id" class="hover:bg-zinc-50 transition-colors">
            <td class="px-4 py-2.5 font-medium text-zinc-900">{{ o.name }}</td>
            <td class="px-4 py-2.5">
              <span class="uppercase text-[11px] font-mono font-medium px-1.5 py-0.5 rounded bg-zinc-100 border border-zinc-200">{{ o.vendor }}</span>
              <span class="ml-2 font-mono text-xs text-zinc-600 tabular-nums">{{ o.ip }}:{{ o.telnet_port }}</span>
            </td>
            <td class="px-4 py-2.5 text-xs font-medium tabular-nums">
              <span class="text-emerald-600">{{ o.online_count }} On</span>
              <span class="text-zinc-300 mx-1">/</span>
              <span class="text-rose-600">{{ o.offline_count }} Off</span>
              <span class="text-zinc-300 mx-1">/</span>
              <span class="text-zinc-400">{{ o.unknown_count }}</span>
            </td>
            <td class="px-4 py-2.5 text-xs">
              <span v-if="o.polling_since" class="text-[var(--color-onebit-primary)] font-medium">Sedang polling...</span>
              <span v-else-if="o.last_poll_error" class="text-rose-600" :title="o.last_poll_error">Gagal: {{ o.last_poll_error.slice(0, 40) }}</span>
              <span v-else-if="o.last_polled_at" class="text-zinc-500 tabular-nums">{{ new Date(o.last_polled_at).toLocaleString('id-ID') }}</span>
              <span v-else class="text-zinc-400">Belum pernah</span>
            </td>
            <td class="px-4 py-2.5 text-right space-x-1 whitespace-nowrap">
              <button v-if="canWrite" @click="pollNow(o)" title="Poll Sekarang" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600 hover:text-zinc-900"><RefreshCw class="w-3.5 h-3.5" /></button>
              <button v-if="canWrite" @click="syncProfiles(o)" title="Sync Profil OLT" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600 hover:text-zinc-900"><Zap class="w-3.5 h-3.5" /></button>
              <button v-if="canWrite" @click="openTerminal(o)" title="Web Terminal" class="p-1.5 rounded-md hover:bg-zinc-100 text-emerald-600"><Terminal class="w-3.5 h-3.5" /></button>
              <button v-if="canWrite" @click="openOltModal(o)" title="Edit" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600"><Edit2 class="w-3.5 h-3.5" /></button>
              <button v-if="canWrite" @click="deleteOlt(o)" title="Hapus" class="p-1.5 rounded-md hover:bg-rose-50 text-rose-600"><Trash2 class="w-3.5 h-3.5" /></button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- TAB: ONUs -->
    <div v-if="activeTab === 'onus'" class="space-y-4">
      <div class="flex flex-wrap gap-3 bg-white p-4 rounded-xl border border-slate-200">
        <select v-model="onuFilter.olt_id" @change="loadOnus" class="border rounded-lg px-3 py-2 text-sm">
          <option value="">Semua OLT</option>
          <option v-for="o in olts" :key="o.id" :value="o.id">{{ o.name }}</option>
        </select>
        <select v-model="onuFilter.status" @change="loadOnus" class="border rounded-lg px-3 py-2 text-sm">
          <option value="">Semua Status</option>
          <option value="online">Online ({{ onuCounts.online || 0 }})</option>
          <option value="gangguan">Gangguan / Offline ({{ onuCounts.gangguan || 0 }})</option>
          <option value="tanpa-riwayat">Tanpa Riwayat ({{ onuCounts['tanpa-riwayat'] || 0 }})</option>
        </select>
        <input v-model="onuFilter.search" @keyup.enter="loadOnus" type="text" placeholder="Cari serial, deskripsi, PPPoE..." class="border rounded-lg px-3 py-2 text-sm flex-1 min-w-[200px]" />
        <button @click="loadOnus" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Cari</button>
      </div>
      <div class="bg-white rounded-xl border border-slate-200 overflow-x-auto">
        <table class="w-full text-xs text-left">
          <thead class="bg-slate-50 text-slate-600 font-semibold border-b">
            <tr>
              <th class="px-3 py-2.5">OLT / PON</th>
              <th class="px-3 py-2.5">Serial</th>
              <th class="px-3 py-2.5">Pelanggan / Deskripsi</th>
              <th class="px-3 py-2.5">PPPoE</th>
              <th class="px-3 py-2.5">Status</th>
              <th class="px-3 py-2.5">Rx / Tx (dBm)</th>
              <th class="px-3 py-2.5">Alasan Mati</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-if="!onus.length"><td colspan="7" class="px-4 py-8 text-center text-slate-400">Tidak ada data ONU.</td></tr>
            <tr v-for="u in onus" :key="`${u.olt_id}-${u.pon_port}-${u.onu_id}`" class="hover:bg-slate-50">
              <td class="px-3 py-2 font-medium">{{ u.olt_name }} <span class="font-mono text-slate-500">{{ u.pon_port }}:{{ u.onu_id }}</span></td>
              <td class="px-3 py-2 font-mono">{{ u.serial }}</td>
              <td class="px-3 py-2">{{ u.description || '-' }}</td>
              <td class="px-3 py-2 font-mono text-blue-700">{{ u.pppoe_username || '-' }}</td>
              <td class="px-3 py-2">
                <span class="px-2 py-0.5 rounded-full font-semibold" :class="u.status === 'online' ? 'bg-emerald-100 text-emerald-700' : 'bg-red-100 text-red-700'">
                  {{ u.status }}
                </span>
              </td>
              <td class="px-3 py-2 font-mono">{{ u.rx_power_dbm ?? '-' }} / {{ u.tx_power_dbm ?? '-' }}</td>
              <td class="px-3 py-2 text-slate-500">{{ u.last_down_reason || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- TAB: Illegal ONUs -->
    <div v-if="activeTab === 'illegal'" class="space-y-6">
      <div class="bg-white rounded-xl border border-slate-200 overflow-hidden">
        <div class="px-4 py-3 border-b font-semibold text-sm">ONU Ilegal / Belum Terdaftar</div>
        <table class="w-full text-sm text-left">
          <thead class="bg-slate-50 text-slate-600 text-xs font-semibold border-b">
            <tr>
              <th class="px-4 py-2.5">OLT</th>
              <th class="px-4 py-2.5">PON Port</th>
              <th class="px-4 py-2.5">Serial</th>
              <th class="px-4 py-2.5">Pertama Terlihat</th>
              <th class="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-if="!illegalOnus.length"><td colspan="5" class="px-4 py-6 text-center text-slate-400">Tidak ada ONU ilegal.</td></tr>
            <tr v-for="ill in illegalOnus" :key="`${ill.olt_id}-${ill.pon_port}-${ill.serial}`">
              <td class="px-4 py-2.5 font-medium">{{ ill.olt_name }}</td>
              <td class="px-4 py-2.5 font-mono text-xs">{{ ill.pon_port }}</td>
              <td class="px-4 py-2.5 font-mono text-xs font-bold">{{ ill.serial }}</td>
              <td class="px-4 py-2.5 text-xs text-slate-500">{{ new Date(ill.first_seen_at).toLocaleString('id-ID') }}</td>
              <td class="px-4 py-2.5 text-right">
                <button v-if="canWrite" @click="openActivate(ill)" class="px-3 py-1 rounded bg-blue-600 text-white text-xs font-semibold hover:bg-blue-700">Aktivasi</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="bg-white rounded-xl border border-slate-200 overflow-hidden">
        <div class="px-4 py-3 border-b font-semibold text-sm">Riwayat Antrean Aktivasi</div>
        <table class="w-full text-xs text-left">
          <thead class="bg-slate-50 text-slate-600 font-semibold border-b">
            <tr>
              <th class="px-4 py-2">Waktu</th>
              <th class="px-4 py-2">OLT / PON</th>
              <th class="px-4 py-2">Serial</th>
              <th class="px-4 py-2">PPPoE</th>
              <th class="px-4 py-2">Status</th>
              <th class="px-4 py-2">Pesan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-for="a in activations" :key="a.id">
              <td class="px-4 py-2">{{ new Date(a.requested_at).toLocaleString('id-ID') }}</td>
              <td class="px-4 py-2">{{ a.olt_name }} {{ a.pon_port }}/{{ a.onu_id }}</td>
              <td class="px-4 py-2 font-mono">{{ a.serial }}</td>
              <td class="px-4 py-2 font-mono">{{ a.pppoe_username || '-' }}</td>
              <td class="px-4 py-2 font-semibold uppercase">{{ a.status }}</td>
              <td class="px-4 py-2 text-slate-500">{{ a.message || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- TAB: SNMP -->
    <div v-if="activeTab === 'snmp'" class="space-y-3">
      <div v-for="s in snmpList" :key="s.olt_id" class="bg-white rounded-xl border border-slate-200 p-4">
        <div class="flex items-center justify-between cursor-pointer" @click="toggleSnmpIfaces(s.olt_id)">
          <div>
            <div class="font-bold text-slate-900">{{ s.olt_name }} <span class="text-xs font-mono text-slate-500">({{ s.ip }})</span></div>
            <div class="text-xs text-slate-500">{{ s.sys_name }} — {{ s.sys_descr }}</div>
          </div>
          <div class="flex items-center gap-3">
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold" :class="s.reachable ? 'bg-emerald-100 text-emerald-700' : 'bg-red-100 text-red-700'">
              {{ s.reachable ? 'Reachable' : 'Unreachable' }}
            </span>
          </div>
        </div>
        <div v-if="expandedSnmpOlt === s.olt_id" class="mt-4 overflow-x-auto border-t pt-3">
          <table class="w-full text-xs text-left">
            <thead class="text-slate-500 border-b">
              <tr><th class="py-1.5">Interface</th><th>Admin/Oper</th><th>Speed</th><th>In</th><th>Out</th><th>Errors</th></tr>
            </thead>
            <tbody class="divide-y">
              <tr v-for="ifc in snmpIfaces" :key="ifc.if_index">
                <td class="py-1.5 font-mono">{{ ifc.name }} <span class="text-slate-400">{{ ifc.alias }}</span></td>
                <td>{{ ifc.admin_status }} / <b :class="ifc.oper_status === 'up' ? 'text-emerald-600' : 'text-red-500'">{{ ifc.oper_status }}</b></td>
                <td>{{ ifc.speed_mbps ? `${ifc.speed_mbps} Mbps` : '-' }}</td>
                <td>{{ formatBps(ifc.in_bps) }}</td>
                <td>{{ formatBps(ifc.out_bps) }}</td>
                <td>{{ (ifc.in_errors || 0) + (ifc.out_errors || 0) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- TAB: Cleanup -->
    <div v-if="activeTab === 'cleanup'" class="space-y-4">
      <div class="flex items-center justify-between bg-white p-4 rounded-xl border border-slate-200">
        <div class="flex items-center gap-3 text-sm">
          <span>Offline lebih dari</span>
          <input v-model.number="cleanupDays" type="number" class="w-20 border rounded-lg px-2 py-1" />
          <span>hari</span>
          <button @click="loadCleanup" class="px-3 py-1.5 rounded-lg border bg-slate-50 font-medium">Preview</button>
        </div>
        <button v-if="canWrite && selectedCleanup.length" @click="runCleanup" class="px-4 py-2 rounded-lg bg-red-600 text-white text-sm font-semibold">
          Hapus {{ selectedCleanup.length }} ONU Terpilih
        </button>
      </div>
      <div class="bg-white rounded-xl border border-slate-200 overflow-x-auto">
        <table class="w-full text-xs text-left">
          <thead class="bg-slate-50 border-b">
            <tr><th class="px-3 py-2"></th><th class="px-3 py-2">OLT / PON</th><th class="px-3 py-2">Serial</th><th class="px-3 py-2">Deskripsi</th><th class="px-3 py-2">Offline Sejak</th></tr>
          </thead>
          <tbody class="divide-y">
            <tr v-if="!cleanupCandidates.length"><td colspan="5" class="px-4 py-6 text-center text-slate-400">Tidak ada kandidat cleanup.</td></tr>
            <tr v-for="u in cleanupCandidates" :key="`${u.olt_id}-${u.pon_port}-${u.onu_id}`">
              <td class="px-3 py-2"><input type="checkbox" @change="toggleCleanupItem(u)" /></td>
              <td class="px-3 py-2">{{ u.olt_name }} {{ u.pon_port }}:{{ u.onu_id }}</td>
              <td class="px-3 py-2 font-mono">{{ u.serial }}</td>
              <td class="px-3 py-2">{{ u.description || '-' }}</td>
              <td class="px-3 py-2">{{ u.offline_since ? new Date(u.offline_since).toLocaleString('id-ID') : '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- TAB: Hierarchy -->
    <div v-if="activeTab === 'hierarchy'" class="grid md:grid-cols-2 gap-6">
      <div class="bg-white rounded-xl border border-slate-200 p-4 space-y-3">
        <h3 class="font-bold text-sm">Tambah Node Lokasi</h3>
        <div class="space-y-2 text-sm">
          <select v-model="newNode.level" class="w-full border rounded-lg px-3 py-2">
            <option value="regions">Region</option>
            <option value="cities">Kota / Kabupaten</option>
            <option value="pops">POP</option>
          </select>
          <select v-if="newNode.level === 'regions' && isSuperadmin" v-model="newNode.tenant_id" class="w-full border rounded-lg px-3 py-2">
            <option v-for="t in tenants" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
          <select v-if="newNode.level === 'cities'" v-model="newNode.parent_id" class="w-full border rounded-lg px-3 py-2">
            <option v-for="r in hierarchy" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <select v-if="newNode.level === 'pops'" v-model="newNode.parent_id" class="w-full border rounded-lg px-3 py-2">
            <template v-for="r in hierarchy" :key="r.id">
              <option v-for="c in r.cities" :key="c.id" :value="c.id">{{ r.name }} / {{ c.name }}</option>
            </template>
          </select>
          <input v-model="newNode.name" type="text" placeholder="Nama lokasi" class="w-full border rounded-lg px-3 py-2" />
          <div v-if="newNode.level === 'pops'" class="pt-1">
            <label class="block text-xs font-medium text-slate-600 mb-1">Titik Lokasi POP (Opsional)</label>
            <MapPinPicker
              v-model:lat="newNode.lat"
              v-model:lng="newNode.lng"
              pin-label="POP"
              pin-color="#2563eb"
              height="180px"
            />
          </div>
          <button v-if="canWrite" @click="addHierarchyNode" class="px-4 py-2 rounded-lg bg-blue-600 text-white font-semibold text-sm">Tambah</button>
        </div>
      </div>
      <div class="bg-white rounded-xl border border-slate-200 p-4 space-y-2 text-sm">
        <h3 class="font-bold">Struktur Region / Kota / POP</h3>
        <div v-for="r in hierarchy" :key="r.id" class="border rounded-lg p-2.5 space-y-1">
          <div class="flex justify-between font-semibold">
            <span>{{ r.name }}</span>
            <button v-if="canWrite" @click="deleteHierarchyNode('regions', r.id)" class="text-xs text-red-600">Hapus</button>
          </div>
          <div v-for="c in r.cities" :key="c.id" class="ml-4 border-l pl-3 space-y-1">
            <div class="flex justify-between text-slate-700">
              <span>{{ c.name }}</span>
              <button v-if="canWrite" @click="deleteHierarchyNode('cities', c.id)" class="text-xs text-red-600">Hapus</button>
            </div>
            <div v-for="p in c.pops" :key="p.id" class="ml-4 flex items-center justify-between gap-2 text-xs text-slate-500">
              <div class="flex items-center gap-2 min-w-0">
                <span>• {{ p.name }}</span>
                <span v-if="typeof p.lat === 'number' && typeof p.lng === 'number'" class="font-mono text-[10px] text-emerald-600">
                  ({{ p.lat.toFixed(4) }}, {{ p.lng.toFixed(4) }})
                </span>
              </div>
              <div v-if="canWrite" class="flex items-center gap-2 shrink-0">
                <button @click="openPopPin(p)" class="text-blue-600 hover:underline flex items-center gap-0.5 cursor-pointer">
                  <MapPin class="w-3 h-3" /> Titikkan
                </button>
                <button @click="deleteHierarchyNode('pops', p.id)" class="text-red-500 cursor-pointer">Hapus</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Modal Pin POP -->
    <div v-if="popPinModal.show" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-lg w-full p-5 space-y-4">
        <div class="flex items-center justify-between">
          <h3 class="text-base font-bold">Titik Lokasi POP: {{ popPinModal.pop?.name }}</h3>
          <button @click="popPinModal.show = false" class="text-slate-400 hover:text-slate-600 cursor-pointer"><X class="w-4 h-4" /></button>
        </div>
        <MapPinPicker
          v-model:lat="popPinModal.lat"
          v-model:lng="popPinModal.lng"
          pin-label="POP"
          pin-color="#2563eb"
          height="240px"
        />
        <div class="flex justify-end gap-2">
          <button @click="popPinModal.show = false" class="px-3 py-1.5 rounded-lg border text-xs font-medium cursor-pointer">Batal</button>
          <button @click="savePopPin" class="px-4 py-1.5 rounded-lg bg-blue-600 text-white text-xs font-semibold cursor-pointer">Simpan Koordinat</button>
        </div>
      </div>
    </div>

    <!-- Modal OLT -->
    <div v-if="showOltModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">{{ oltForm.id ? 'Edit OLT' : 'Tambah OLT' }}</h3>
        <div class="space-y-3 text-sm">
          <div v-if="isSuperadmin && !oltForm.id">
            <label class="block font-medium mb-1">Tenant</label>
            <select v-model="oltForm.tenant_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="t in tenants" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Nama OLT</label>
            <input v-model="oltForm.name" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Vendor / Template</label>
              <select v-model="oltForm.vendor" class="w-full border rounded-lg px-3 py-2">
                <option v-for="t in templates" :key="t.slug" :value="t.slug">{{ t.name }}</option>
              </select>
            </div>
            <div>
              <label class="block font-medium mb-1">POP (Opsional)</label>
              <select v-model="oltForm.pop_id" class="w-full border rounded-lg px-3 py-2">
                <option value="">- Tanpa POP -</option>
                <option v-for="p in allPops" :key="p.id" :value="p.id">{{ p.label }}</option>
              </select>
            </div>
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div class="col-span-2">
              <label class="block font-medium mb-1">IP OLT</label>
              <input v-model="oltForm.ip" type="text" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">Port Telnet</label>
              <input v-model="oltForm.telnet_port" type="number" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Username</label>
              <input v-model="oltForm.username" type="text" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">Password</label>
              <input v-model="oltForm.password" type="password" :placeholder="oltForm.id ? '(tidak diubah)' : ''" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
          <div>
            <label class="block font-medium mb-1">SNMP Community (Opsional)</label>
            <input v-model="oltForm.snmp_community" type="text" placeholder="public" class="w-full border rounded-lg px-3 py-2" />
          </div>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showOltModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitOlt" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Simpan</button>
        </div>
      </div>
    </div>

    <!-- Modal Activate ONU -->
    <div v-if="showActivateModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">Aktivasi ONU ({{ activateForm.serial }})</h3>
        <div class="space-y-3 text-sm">
          <div class="text-xs text-slate-500">OLT: <b>{{ activateForm.olt_name }}</b> | PON: <b>{{ activateForm.pon_port }}</b></div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Line Profile ID</label>
              <input v-model="activateForm.line_profile" type="number" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">Service Profile ID</label>
              <input v-model="activateForm.service_profile" type="number" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
          <div>
            <label class="block font-medium mb-1">Pilih dari Pelanggan PPPoE (Opsional)</label>
            <select @change="onSelectPppoeUser($event.target.value)" class="w-full border rounded-lg px-3 py-2">
              <option value="">-- Isi manual di bawah --</option>
              <option v-for="u in pppoeUsers" :key="u.id" :value="u.username">{{ u.username }} ({{ u.fullName || 'Tanpa nama' }})</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Deskripsi ONU</label>
            <input v-model="activateForm.description" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Username PPPoE</label>
              <input v-model="activateForm.pppoe_username" type="text" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">Password PPPoE</label>
              <input v-model="activateForm.pppoe_password" type="text" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
          <label class="inline-flex items-center gap-2"><input v-model="activateForm.save_config" type="checkbox" /> Save config ke startup-config</label>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showActivateModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitActivate" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Aktifkan</button>
        </div>
      </div>
    </div>

    <!-- Modal Web Terminal -->
    <div v-if="terminalOlt" class="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4">
      <div class="bg-slate-900 rounded-xl max-w-4xl w-full p-4 space-y-3">
        <div class="flex items-center justify-between text-white">
          <span class="font-bold text-sm">Terminal OLT: {{ terminalOlt.name }} ({{ terminalOlt.ip }})</span>
          <button @click="closeTerminal" class="p-1 rounded hover:bg-slate-800"><X class="w-4 h-4" /></button>
        </div>
        <div ref="terminalEl" class="h-96 w-full rounded overflow-hidden"></div>
      </div>
    </div>
  </div>
</template>
