<script setup>
import { ref, computed, onMounted } from 'vue'
import { Plus, RefreshCw, Terminal, Trash2, Power, Unplug, KeyRound, Server, ArrowRightLeft, Copy, Check, Link2 } from '@lucide/vue'
import { tunnelApi } from '../../api/tunnel.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()
const canWrite = computed(() => auth.role !== 'viewer')
const isSuperadmin = computed(() => auth.role === 'superadmin')

const activeTab = ref('accounts')
const loading = ref(true)
const error = ref('')
const successMsg = ref('')

const servers = ref([])
const accounts = ref([])
const forwards = ref([])
const tenants = ref([])
const live = ref({ accounts: {}, errors: {} })

// Modals
const showAccountModal = ref(false)
const showServerModal = ref(false)
const showForwardModal = ref(false)
const showConnectModal = ref(false)
const showNasModal = ref(false)

const connectInfo = ref(null)
const copied = ref(false)
const serverStatus = ref(null)

const accountForm = ref({
  tenant_id: '', server_id: '', customer: '', username: '', type: 'l2tp', password: '', notes: ''
})
const serverForm = ref({
  id: null, name: '', host: '', api_port: 8729, api_tls: true, tls_skip_verify: true,
  username: '', password: '', public_address: '', vpn_pool: '10.200.0.0/24',
  local_address: '10.200.0.1', default_profile: 'default', wg_interface: '',
  location: '', public_enabled: true, forward_start: 10000, forward_end: 20000, notes: ''
})
const forwardForm = ref({
  tenant_id: '', vpn_account_id: '', name: '', protocol: 'tcp', target_port: 8291
})
const nasForm = ref({
  account_id: null, name: '', secret: '', api_username: 'admin', api_password: '', api_port: 8728
})

async function loadAll() {
  loading.value = true
  error.value = ''
  try {
    const [srvs, accs, fwds] = await Promise.all([
      tunnelApi.listServers(),
      tunnelApi.listAccounts(),
      tunnelApi.listForwards(),
    ])
    servers.value = srvs || []
    accounts.value = accs || []
    forwards.value = fwds || []
    if (isSuperadmin.value) {
      tenants.value = await listTenants()
    }
    refreshLive()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function refreshLive() {
  try {
    live.value = await tunnelApi.liveAccounts()
  } catch {
    // ignore background live errors
  }
}

function flash(msg) {
  successMsg.value = msg
  setTimeout(() => { successMsg.value = '' }, 4000)
}

function openCreateAccount() {
  accountForm.value = {
    tenant_id: tenants.value[0]?.id || '',
    server_id: servers.value[0]?.id || '',
    customer: '', username: '', type: 'l2tp', password: '', notes: ''
  }
  showAccountModal.value = true
}

async function submitAccount() {
  error.value = ''
  try {
    const payload = { ...accountForm.value }
    if (payload.tenant_id) payload.tenant_id = Number(payload.tenant_id)
    else delete payload.tenant_id
    payload.server_id = Number(payload.server_id)
    await tunnelApi.createAccount(payload)
    showAccountModal.value = false
    flash('Akun VPN Tunnel berhasil dibuat di CHR')
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function openConnect(acc) {
  error.value = ''
  try {
    connectInfo.value = await tunnelApi.connectAccount(acc.id)
    copied.value = false
    showConnectModal.value = true
  } catch (e) {
    error.value = e.message
  }
}

function copyScript(text) {
  navigator.clipboard.writeText(text)
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}

async function toggleAccount(acc) {
  try {
    await tunnelApi.toggleAccount(acc.id, !acc.disabled)
    flash(acc.disabled ? 'Tunnel diaktifkan' : 'Tunnel dinonaktifkan')
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function disconnectAccount(acc) {
  try {
    await tunnelApi.disconnectAccount(acc.id)
    flash('Sesi tunnel diputus')
    refreshLive()
  } catch (e) {
    error.value = e.message
  }
}

async function deleteAccount(acc) {
  if (!confirm(`Hapus tunnel "${acc.username}" dari CHR dan database?`)) return
  try {
    await tunnelApi.deleteAccount(acc.id)
    flash('Akun tunnel dihapus')
    await loadAll()
  } catch (e) {
    if (confirm(`${e.message}\n\nPaksa hapus dari database saja?`)) {
      await tunnelApi.deleteAccount(acc.id, true)
      await loadAll()
    }
  }
}

function openRegisterNas(acc) {
  nasForm.value = {
    account_id: acc.id,
    name: acc.customer,
    secret: '',
    api_username: 'admin',
    api_password: '',
    api_port: 8728
  }
  showNasModal.value = true
}

async function submitRegisterNas() {
  try {
    const res = await tunnelApi.registerAsNas(nasForm.value.account_id, nasForm.value)
    showNasModal.value = false
    flash(`NAS "${res.name}" (${res.ip_address}) berhasil didaftarkan! Secret: ${res.secret}`)
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

function openCreateForward() {
  forwardForm.value = {
    tenant_id: tenants.value[0]?.id || '',
    vpn_account_id: accounts.value[0]?.id || '',
    name: 'Winbox',
    protocol: 'tcp',
    target_port: 8291
  }
  showForwardModal.value = true
}

async function submitForward() {
  try {
    const payload = { ...forwardForm.value }
    if (payload.tenant_id) payload.tenant_id = Number(payload.tenant_id)
    else delete payload.tenant_id
    payload.vpn_account_id = Number(payload.vpn_account_id)
    payload.target_port = Number(payload.target_port)
    await tunnelApi.createForward(payload)
    showForwardModal.value = false
    flash('Port forwarding berhasil dibuat di CHR')
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function toggleForward(f) {
  try {
    await tunnelApi.toggleForward(f.id, !f.disabled)
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function deleteForward(f) {
  if (!confirm(`Hapus port forward "${f.name}"?`)) return
  try {
    await tunnelApi.deleteForward(f.id)
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

function openServerModal(srv = null) {
  if (srv) {
    serverForm.value = { ...srv, password: '' }
  } else {
    serverForm.value = {
      id: null, name: '', host: '', api_port: 8729, api_tls: true, tls_skip_verify: true,
      username: '', password: '', public_address: '', vpn_pool: '10.200.0.0/24',
      local_address: '10.200.0.1', default_profile: 'default', wg_interface: '',
      location: '', public_enabled: true, forward_start: 10000, forward_end: 20000, notes: ''
    }
  }
  showServerModal.value = true
}

async function submitServer() {
  try {
    const payload = {
      ...serverForm.value,
      api_port: Number(serverForm.value.api_port),
      forward_start: Number(serverForm.value.forward_start),
      forward_end: Number(serverForm.value.forward_end),
    }
    if (payload.id) {
      await tunnelApi.updateServer(payload.id, payload)
      flash('Server CHR diperbarui')
    } else {
      await tunnelApi.createServer(payload)
      flash('Server CHR ditambahkan')
    }
    showServerModal.value = false
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

async function checkServerStatus(srv) {
  serverStatus.value = null
  try {
    serverStatus.value = { name: srv.name, ...(await tunnelApi.serverStatus(srv.id)) }
  } catch (e) {
    error.value = e.message
  }
}

async function deleteServer(srv) {
  if (!confirm(`Hapus server CHR "${srv.name}"?`)) return
  try {
    await tunnelApi.deleteServer(srv.id)
    await loadAll()
  } catch (e) {
    error.value = e.message
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">VPN Tunnel &amp; Port Forwarding</h1>
        <p class="text-xs text-zinc-500 mt-0.5">Hubungkan router MikroTik tanpa IP publik ke RADIUS melalui CHR</p>
      </div>
      <div class="flex items-center gap-2">
        <button @click="loadAll" class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md border border-zinc-200 bg-white text-xs font-medium text-zinc-700 hover:bg-zinc-50 transition-colors cursor-pointer">
          <RefreshCw class="w-3.5 h-3.5" /> Refresh
        </button>
        <button v-if="canWrite && activeTab === 'accounts'" @click="openCreateAccount" class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium transition-colors cursor-pointer">
          <Plus class="w-3.5 h-3.5" /> Buat Tunnel
        </button>
        <button v-if="canWrite && activeTab === 'forwards'" @click="openCreateForward" class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium transition-colors cursor-pointer">
          <Plus class="w-3.5 h-3.5" /> Buka Port
        </button>
        <button v-if="isSuperadmin && activeTab === 'servers'" @click="openServerModal()" class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] text-xs font-medium transition-colors cursor-pointer">
          <Plus class="w-3.5 h-3.5" /> Tambah CHR
        </button>
      </div>
    </div>

    <div v-if="error" class="p-3 rounded-lg bg-rose-50 border border-rose-200 text-rose-700 text-xs">{{ error }}</div>
    <div v-if="successMsg" class="p-3 rounded-lg bg-emerald-50 border border-emerald-200 text-emerald-700 text-xs">{{ successMsg }}</div>

    <!-- Tabs -->
    <div class="flex gap-1 border-b border-slate-200">
      <button @click="activeTab = 'accounts'" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'accounts' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        Akun VPN ({{ accounts.length }})
      </button>
      <button @click="activeTab = 'forwards'" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'forwards' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        Port Forwarding ({{ forwards.length }})
      </button>
      <button v-if="isSuperadmin" @click="activeTab = 'servers'" class="px-3.5 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer" :class="activeTab === 'servers' ? 'border-[#009CDC] text-[#0077B6] dark:text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-800'">
        CHR Servers ({{ servers.length }})
      </button>
    </div>

    <!-- VPN Accounts Table -->
    <div v-if="activeTab === 'accounts'" class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-[13px] text-left">
          <thead class="bg-zinc-50 text-zinc-500 text-xs font-medium border-b border-zinc-200">
            <tr>
              <th class="px-4 py-2.5">Router / Label</th>
              <th class="px-4 py-2.5">Username</th>
              <th class="px-4 py-2.5">Tipe &amp; CHR</th>
              <th class="px-4 py-2.5">IP Tunnel</th>
              <th class="px-4 py-2.5">Status</th>
              <th class="px-4 py-2.5">NAS RADIUS</th>
              <th class="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-zinc-100">
            <tr v-if="!accounts.length && !loading">
              <td colspan="7" class="px-4 py-8 text-center text-xs text-zinc-400">Belum ada akun VPN tunnel.</td>
            </tr>
            <tr v-for="acc in accounts" :key="acc.id" class="hover:bg-zinc-50 transition-colors">
              <td class="px-4 py-2.5 font-medium text-zinc-900">{{ acc.customer }}</td>
              <td class="px-4 py-2.5 font-mono text-xs text-zinc-700">{{ acc.username }}</td>
              <td class="px-4 py-2.5">
                <span class="uppercase text-[11px] font-mono font-medium px-1.5 py-0.5 rounded bg-zinc-100 text-zinc-700 border border-zinc-200">{{ acc.type }}</span>
                <span class="ml-1.5 text-xs text-zinc-500">{{ acc.server_name }}</span>
              </td>
              <td class="px-4 py-2.5 font-mono text-xs font-medium text-zinc-900 tabular-nums">{{ acc.tunnel_ip }}</td>
              <td class="px-4 py-2.5">
                <template v-if="acc.disabled">
                  <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-zinc-100 text-zinc-600">
                    <span class="w-1.5 h-1.5 rounded-full bg-zinc-400"></span>Nonaktif
                  </span>
                </template>
                <template v-else-if="live.accounts?.[acc.id]?.online">
                  <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-emerald-500/10 text-emerald-700 border border-emerald-500/20">
                    <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>Online
                  </span>
                  <div class="text-[11px] font-mono text-zinc-400 mt-0.5">{{ live.accounts[acc.id].uptime || live.accounts[acc.id].last_handshake }}</div>
                </template>
                <template v-else-if="live.accounts?.[acc.id]?.missing">
                  <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-amber-500/10 text-amber-700 border border-amber-500/20">
                    <span class="w-1.5 h-1.5 rounded-full bg-amber-500"></span>Hilang di CHR
                  </span>
                </template>
                <template v-else>
                  <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-zinc-100 text-zinc-500">
                    <span class="w-1.5 h-1.5 rounded-full bg-zinc-400"></span>Offline
                  </span>
                </template>
              </td>
              <td class="px-4 py-2.5">
                <span v-if="acc.nas_id" class="inline-flex items-center gap-1 text-[11px] font-medium text-emerald-700 bg-emerald-500/10 border border-emerald-500/20 px-2 py-0.5 rounded-md">
                  <Link2 class="w-3 h-3" /> {{ acc.nas_name || `NAS #${acc.nas_id}` }}
                </span>
                <button v-else-if="canWrite" @click="openRegisterNas(acc)" class="text-xs font-medium text-[#0077B6] dark:text-[#009CDC] hover:underline cursor-pointer">
                  + Jadikan NAS
                </button>
              </td>
              <td class="px-4 py-2.5 text-right space-x-1 whitespace-nowrap">
                <button @click="openConnect(acc)" title="Script MikroTik" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600 hover:text-zinc-900">
                  <Terminal class="w-3.5 h-3.5" />
                </button>
                <button v-if="canWrite" @click="toggleAccount(acc)" :title="acc.disabled ? 'Aktifkan' : 'Nonaktifkan'" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600">
                  <Power class="w-3.5 h-3.5" />
                </button>
                <button v-if="canWrite && acc.type !== 'wireguard'" @click="disconnectAccount(acc)" title="Putus Sesi" class="p-1.5 rounded-md hover:bg-zinc-100 text-amber-600">
                  <Unplug class="w-3.5 h-3.5" />
                </button>
                <button v-if="canWrite" @click="deleteAccount(acc)" title="Hapus" class="p-1.5 rounded-md hover:bg-rose-50 text-rose-600">
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Port Forwards Table -->
    <div v-if="activeTab === 'forwards'" class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-[13px] text-left">
          <thead class="bg-zinc-50 text-zinc-500 text-xs font-medium border-b border-zinc-200">
            <tr>
              <th class="px-4 py-2.5">Nama</th>
              <th class="px-4 py-2.5">Alamat Publik</th>
              <th class="px-4 py-2.5">Tujuan Tunnel</th>
              <th class="px-4 py-2.5">Protokol</th>
              <th class="px-4 py-2.5">Status</th>
              <th class="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-zinc-100">
            <tr v-if="!forwards.length">
              <td colspan="6" class="px-4 py-8 text-center text-xs text-zinc-400">Belum ada port forwarding.</td>
            </tr>
            <tr v-for="f in forwards" :key="f.id" class="hover:bg-zinc-50 transition-colors">
              <td class="px-4 py-2.5 font-medium text-zinc-900">{{ f.name }}</td>
              <td class="px-4 py-2.5 font-mono text-xs font-medium text-zinc-900 tabular-nums">{{ f.public_address }}:{{ f.public_port }}</td>
              <td class="px-4 py-2.5 font-mono text-xs text-zinc-600 tabular-nums">{{ f.tunnel_ip }}:{{ f.target_port }} ({{ f.vpn_username }})</td>
              <td class="px-4 py-2.5 uppercase text-[11px] font-mono font-medium">{{ f.protocol }}</td>
              <td class="px-4 py-2.5">
                <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium" :class="f.disabled ? 'bg-zinc-100 text-zinc-600' : 'bg-emerald-500/10 text-emerald-700 border border-emerald-500/20'">
                  <span class="w-1.5 h-1.5 rounded-full" :class="f.disabled ? 'bg-zinc-400' : 'bg-emerald-500'"></span>
                  {{ f.disabled ? 'Nonaktif' : 'Aktif' }}
                </span>
              </td>
              <td class="px-4 py-2.5 text-right space-x-1">
                <button v-if="canWrite" @click="toggleForward(f)" class="p-1.5 rounded-md hover:bg-zinc-100 text-zinc-600"><Power class="w-3.5 h-3.5" /></button>
                <button v-if="canWrite" @click="deleteForward(f)" class="p-1.5 rounded-md hover:bg-rose-50 text-rose-600"><Trash2 class="w-3.5 h-3.5" /></button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- CHR Servers (Superadmin) -->
    <div v-if="activeTab === 'servers' && isSuperadmin" class="space-y-4">
      <div v-if="serverStatus" class="p-4 rounded-xl bg-slate-900 text-slate-100 text-xs space-y-1">
        <div class="font-bold text-sm">{{ serverStatus.name }} — {{ serverStatus.identity }} (RouterOS {{ serverStatus.version }})</div>
        <div>Board: {{ serverStatus.board }} | Uptime: {{ serverStatus.uptime }} | CPU: {{ serverStatus.cpu_load }}%</div>
        <div>Services:
          <span v-for="(st, k) in serverStatus.services" :key="k" class="mr-3">
            {{ k.toUpperCase() }}: <b :class="st.enabled ? 'text-emerald-400' : 'text-red-400'">{{ st.enabled ? 'ON' : 'OFF' }}</b>
          </span>
        </div>
      </div>
      <div class="bg-white rounded-xl border border-slate-200 overflow-hidden">
        <table class="w-full text-sm text-left">
          <thead class="bg-slate-50 text-slate-600 font-semibold border-b border-slate-200">
            <tr>
              <th class="px-4 py-3">Nama CHR</th>
              <th class="px-4 py-3">Host API</th>
              <th class="px-4 py-3">Alamat Publik</th>
              <th class="px-4 py-3">VPN Pool</th>
              <th class="px-4 py-3">Port Forward</th>
              <th class="px-4 py-3">Akun</th>
              <th class="px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-for="srv in servers" :key="srv.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-3 font-medium">{{ srv.name }}</td>
              <td class="px-4 py-3 font-mono text-xs">{{ srv.host }}:{{ srv.api_port }}</td>
              <td class="px-4 py-3 font-mono text-xs">{{ srv.public_address }}</td>
              <td class="px-4 py-3 font-mono text-xs">{{ srv.vpn_pool }} ({{ srv.local_address }})</td>
              <td class="px-4 py-3 font-mono text-xs">{{ srv.forward_start }}-{{ srv.forward_end }}</td>
              <td class="px-4 py-3">{{ srv.account_count }}</td>
              <td class="px-4 py-3 text-right space-x-2">
                <button @click="checkServerStatus(srv)" class="text-xs font-semibold text-blue-600 hover:underline">Cek Status</button>
                <button @click="openServerModal(srv)" class="text-xs font-semibold text-slate-600 hover:underline">Edit</button>
                <button @click="deleteServer(srv)" class="text-xs font-semibold text-red-600 hover:underline">Hapus</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Modal Create VPN Account -->
    <div v-if="showAccountModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">Buat Akun VPN Tunnel</h3>
        <div class="space-y-3 text-sm">
          <div v-if="isSuperadmin">
            <label class="block font-medium mb-1">Tenant</label>
            <select v-model="accountForm.tenant_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="t in tenants" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Server CHR</label>
            <select v-model="accountForm.server_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }} ({{ s.public_address }})</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Nama Router / Label</label>
            <input v-model="accountForm.customer" type="text" placeholder="contoh: Router POP Sukabumi" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Tipe VPN</label>
              <select v-model="accountForm.type" class="w-full border rounded-lg px-3 py-2">
                <option value="l2tp">L2TP</option>
                <option value="sstp">SSTP</option>
                <option value="ovpn">OpenVPN</option>
                <option value="wireguard">WireGuard</option>
                <option value="pptp">PPTP</option>
              </select>
            </div>
            <div>
              <label class="block font-medium mb-1">Username</label>
              <input v-model="accountForm.username" type="text" placeholder="rtr-pop1" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
          <div v-if="accountForm.type !== 'wireguard'">
            <label class="block font-medium mb-1">Password (kosongkan untuk acak)</label>
            <input v-model="accountForm.password" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="showAccountModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitAccount" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Simpan</button>
        </div>
      </div>
    </div>

    <!-- Modal Connection Script -->
    <div v-if="showConnectModal && connectInfo" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-2xl w-full p-6 space-y-4">
        <div class="flex items-center justify-between">
          <h3 class="text-lg font-bold">Script MikroTik &amp; Kredensial ({{ connectInfo.type.toUpperCase() }})</h3>
          <button @click="copyScript(connectInfo.mikrotik_script)" class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-100 text-xs font-semibold hover:bg-slate-200">
            <Check v-if="copied" class="w-3.5 h-3.5 text-emerald-600" />
            <Copy v-else class="w-3.5 h-3.5" />
            {{ copied ? 'Tersalin' : 'Salin Script' }}
          </button>
        </div>
        <div class="grid grid-cols-2 gap-3 text-xs bg-slate-50 p-3 rounded-lg border">
          <div>Server: <b class="font-mono">{{ connectInfo.server_address }}</b></div>
          <div>IP Tunnel: <b class="font-mono text-blue-700">{{ connectInfo.tunnel_ip }}</b></div>
          <div v-if="connectInfo.username">Username: <b class="font-mono">{{ connectInfo.username }}</b></div>
          <div v-if="connectInfo.password">Password: <b class="font-mono">{{ connectInfo.password }}</b></div>
        </div>
        <pre class="bg-slate-900 text-emerald-300 p-4 rounded-lg text-xs overflow-x-auto whitespace-pre-wrap font-mono">{{ connectInfo.mikrotik_script }}</pre>
        <div v-if="connectInfo.wg_conf" class="space-y-1">
          <div class="text-xs font-semibold text-slate-600">WireGuard .conf</div>
          <pre class="bg-slate-900 text-slate-200 p-3 rounded-lg text-xs overflow-x-auto font-mono">{{ connectInfo.wg_conf }}</pre>
        </div>
        <div class="flex justify-end">
          <button @click="showConnectModal = false" class="px-4 py-2 rounded-lg bg-slate-800 text-white text-sm">Tutup</button>
        </div>
      </div>
    </div>

    <!-- Modal Register as NAS -->
    <div v-if="showNasModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">Daftarkan Tunnel sebagai NAS RADIUS</h3>
        <div class="space-y-3 text-sm">
          <div>
            <label class="block font-medium mb-1">Nama NAS</label>
            <input v-model="nasForm.name" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">RADIUS Secret (kosongkan untuk acak)</label>
            <input v-model="nasForm.secret" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="grid grid-cols-3 gap-2">
            <div>
              <label class="block font-medium mb-1">API User</label>
              <input v-model="nasForm.api_username" type="text" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">API Pass</label>
              <input v-model="nasForm.api_password" type="password" class="w-full border rounded-lg px-3 py-2" />
            </div>
            <div>
              <label class="block font-medium mb-1">API Port</label>
              <input v-model="nasForm.api_port" type="number" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showNasModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitRegisterNas" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Daftarkan NAS</button>
        </div>
      </div>
    </div>

    <!-- Modal Create Port Forward -->
    <div v-if="showForwardModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4">
      <div class="bg-white rounded-xl max-w-md w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">Buka Port Forwarding Publik</h3>
        <div class="space-y-3 text-sm">
          <div v-if="isSuperadmin">
            <label class="block font-medium mb-1">Tenant</label>
            <select v-model="forwardForm.tenant_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="t in tenants" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Akun VPN Tunnel</label>
            <select v-model="forwardForm.vpn_account_id" class="w-full border rounded-lg px-3 py-2">
              <option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.customer }} ({{ a.tunnel_ip }})</option>
            </select>
          </div>
          <div>
            <label class="block font-medium mb-1">Nama Rule</label>
            <input v-model="forwardForm.name" type="text" placeholder="Winbox / API / Webfig" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block font-medium mb-1">Protokol</label>
              <select v-model="forwardForm.protocol" class="w-full border rounded-lg px-3 py-2">
                <option value="tcp">TCP</option>
                <option value="udp">UDP</option>
              </select>
            </div>
            <div>
              <label class="block font-medium mb-1">Port Tujuan di Router</label>
              <input v-model="forwardForm.target_port" type="number" class="w-full border rounded-lg px-3 py-2" />
            </div>
          </div>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showForwardModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitForward" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Buka Port</button>
        </div>
      </div>
    </div>

    <!-- Modal CHR Server -->
    <div v-if="showServerModal" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4 overflow-y-auto">
      <div class="bg-white rounded-xl max-w-lg w-full p-6 space-y-4">
        <h3 class="text-lg font-bold">{{ serverForm.id ? 'Edit CHR Server' : 'Tambah CHR Server' }}</h3>
        <div class="grid grid-cols-2 gap-3 text-sm">
          <div>
            <label class="block font-medium mb-1">Nama</label>
            <input v-model="serverForm.name" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Host / IP Manajemen</label>
            <input v-model="serverForm.host" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">API Port</label>
            <input v-model="serverForm.api_port" type="number" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div class="flex items-center gap-4 pt-6">
            <label class="inline-flex items-center gap-1.5"><input v-model="serverForm.api_tls" type="checkbox" /> API-SSL</label>
            <label class="inline-flex items-center gap-1.5"><input v-model="serverForm.tls_skip_verify" type="checkbox" /> Skip Verify</label>
          </div>
          <div>
            <label class="block font-medium mb-1">Username API</label>
            <input v-model="serverForm.username" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Password API</label>
            <input v-model="serverForm.password" type="password" :placeholder="serverForm.id ? '(tidak diubah)' : ''" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Alamat Publik (untuk client)</label>
            <input v-model="serverForm.public_address" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">VPN Pool (CIDR)</label>
            <input v-model="serverForm.vpn_pool" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Local Address</label>
            <input v-model="serverForm.local_address" type="text" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">WireGuard Interface (opsional)</label>
            <input v-model="serverForm.wg_interface" type="text" placeholder="wg-tunnel" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Port Forward Awal</label>
            <input v-model="serverForm.forward_start" type="number" class="w-full border rounded-lg px-3 py-2" />
          </div>
          <div>
            <label class="block font-medium mb-1">Port Forward Akhir</label>
            <input v-model="serverForm.forward_end" type="number" class="w-full border rounded-lg px-3 py-2" />
          </div>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="showServerModal = false" class="px-4 py-2 rounded-lg border text-sm">Batal</button>
          <button @click="submitServer" class="px-4 py-2 rounded-lg bg-blue-600 text-white text-sm font-semibold">Simpan</button>
        </div>
      </div>
    </div>
  </div>
</template>
