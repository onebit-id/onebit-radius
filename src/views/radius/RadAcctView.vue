<script setup>
import { ref, onMounted, onUnmounted, computed } from 'vue'
import {
  Activity,
  Search,
  RefreshCw,
  Wifi,
  Download,
  Upload,
  Clock,
  Zap,
  Server,
  UserX,
  CheckCircle,
  AlertTriangle,
  Info,
  X
} from '@lucide/vue'
import { list, getStats, kick } from '../../api/radacct.js'
import { useAuthStore } from '../../stores/auth.js'
import PaginationBar from '../../components/ui/PaginationBar.vue'
import { usePagination } from '../../composables/usePagination.js'

const auth = useAuthStore()

const sessions = ref([])
const stats = ref({
  totalSessions: 0,
  activeSessions: 0,
  totalUploadOctets: 0,
  totalDownloadOctets: 0,
  totalSessionSeconds: 0
})

const loading = ref(true)
const actionLoading = ref(false)
const error = ref(null)
const successMessage = ref(null)

const activeTab = ref('ACTIVE') // ACTIVE, CLOSED, ALL
const searchQuery = ref('')
const autoRefresh = ref(true)
let refreshTimer = null

const selectedSession = ref(null)
const showDetailModal = ref(false)

const canKick = computed(() => ['superadmin', 'tenant_admin', 'operator'].includes(auth.role))

function formatBytes(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

function formatDuration(seconds) {
  if (!seconds || seconds <= 0) return '0 dtk'
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = seconds % 60
  if (h > 0) return `${h}j ${m}m ${s}s`
  if (m > 0) return `${m}m ${s}s`
  return `${s}s`
}

const filteredSessions = computed(() => {
  return sessions.value.filter((s) => {
    const matchTab =
      activeTab.value === 'ALL' ||
      (activeTab.value === 'ACTIVE' && s.isActive) ||
      (activeTab.value === 'CLOSED' && !s.isActive)

    const q = searchQuery.value.toLowerCase().trim()
    const matchSearch =
      !q ||
      s.username?.toLowerCase().includes(q) ||
      s.customerName?.toLowerCase().includes(q) ||
      s.framedIpAddress?.toLowerCase().includes(q) ||
      s.callingStationId?.toLowerCase().includes(q) ||
      s.nasIpAddress?.toLowerCase().includes(q) ||
      s.acctSessionId?.toLowerCase().includes(q)

    return matchTab && matchSearch
  })
})

const {
  currentPage,
  pageSize,
  totalItems,
  totalPages,
  paginatedItems: paginatedSessions,
} = usePagination(filteredSessions, 10)

async function loadData() {
  error.value = null
  try {
    const [sessData, statsData] = await Promise.all([
      list({ status: activeTab.value, limit: 150 }),
      getStats().catch(() => null)
    ])
    sessions.value = sessData || []
    if (statsData) {
      stats.value = statsData
    }
  } catch (e) {
    error.value = e.message || 'Gagal memuat log sesi RADIUS'
  } finally {
    loading.value = false
  }
}

async function handleKick(username) {
  if (!confirm(`Putuskan koneksi (kick session) untuk user ${username}? Akun akan di-disconnect via RADIUS CoA / MikroTik API.`)) {
    return
  }
  actionLoading.value = true
  try {
    await kick(username)
    successMessage.value = `Sesi ${username} berhasil diputus.`
    setTimeout(() => (successMessage.value = null), 4000)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal memutuskan sesi')
  } finally {
    actionLoading.value = false
  }
}

function openDetail(s) {
  selectedSession.value = s
  showDetailModal.value = true
}

function toggleAutoRefresh() {
  autoRefresh.value = !autoRefresh.value
  setupTimer()
}

function setupTimer() {
  if (refreshTimer) {
    clearInterval(refreshTimer)
    refreshTimer = null
  }
  if (autoRefresh.value) {
    refreshTimer = setInterval(() => {
      loadData()
    }, 8000) // Poll every 8 seconds
  }
}

onMounted(() => {
  loadData()
  setupTimer()
})

onUnmounted(() => {
  if (refreshTimer) clearInterval(refreshTimer)
})
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">
          Sesi &amp; Log RADIUS
        </h1>
        <p class="text-xs text-zinc-500 mt-0.5">
          Monitoring sesi aktif langsung, pemakaian kuota, dan riwayat radacct.
        </p>
      </div>

      <div class="flex items-center gap-2">
        <button
          @click="toggleAutoRefresh"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-md border transition-colors cursor-pointer"
          :class="autoRefresh ? 'bg-emerald-500/10 border-emerald-500/20 text-emerald-700' : 'bg-white border-zinc-200 text-zinc-600 hover:bg-zinc-50'"
        >
          <span class="w-1.5 h-1.5 rounded-full" :class="autoRefresh ? 'bg-emerald-500' : 'bg-zinc-400'"></span>
          <span>Auto-Refresh: {{ autoRefresh ? 'ON' : 'OFF' }}</span>
        </button>

        <button
          @click="loadData"
          :disabled="loading"
          class="inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs font-medium text-[var(--btn-primary-text)] bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] rounded-md transition-colors disabled:opacity-50 cursor-pointer"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>Refresh</span>
        </button>
      </div>
    </div>

    <!-- Alert Notifications -->
    <div v-if="successMessage" class="p-3 bg-emerald-50 border border-emerald-200 text-emerald-800 rounded-lg text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0 text-emerald-600" />
      <span>{{ successMessage }}</span>
    </div>
    <div v-if="error" class="p-3 bg-rose-50 border border-rose-200 text-rose-800 rounded-lg text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0 text-rose-600" />
      <span>{{ error }}</span>
    </div>

    <!-- Statistics Overview Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Sesi Online</span>
          <Wifi class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <div class="flex items-center gap-2 mt-2">
          <span class="text-2xl font-semibold text-emerald-600 tabular-nums">{{ stats.activeSessions }}</span>
          <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>
        </div>
        <p class="text-[11px] text-zinc-400 mt-1">Pelanggan terhubung</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Total Download</span>
          <Download class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ formatBytes(stats.totalDownloadOctets) }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Traffic masuk ke client</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Total Upload</span>
          <Upload class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ formatBytes(stats.totalUploadOctets) }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Traffic keluar client</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Riwayat Sesi</span>
          <Clock class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ stats.totalSessions }}</p>
        <p class="text-[11px] text-zinc-400 mt-1 tabular-nums">{{ formatDuration(stats.totalSessionSeconds) }} uptime</p>
      </div>
    </div>

    <!-- Main Table Card -->
    <div class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <!-- Toolbar & Status Tabs -->
      <div class="p-4 border-b border-slate-200 flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div class="flex items-center gap-1.5 overflow-x-auto pb-1 md:pb-0">
          <button
            v-for="tab in [
              { key: 'ACTIVE', label: 'Sesi Aktif Online (Live)' },
              { key: 'CLOSED', label: 'Riwayat Selesai (Closed)' },
              { key: 'ALL', label: 'Semua Log' }
            ]"
            :key="tab.key"
            @click="activeTab = tab.key; loadData()"
            class="px-3.5 py-1.5 text-xs font-medium rounded-lg transition-colors whitespace-nowrap"
            :class="activeTab === tab.key ? 'bg-blue-600 text-white font-semibold shadow-sm' : 'bg-slate-100 text-slate-600 hover:bg-slate-200'"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="relative w-full md:w-80">
          <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-slate-400 pointer-events-none" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari CID / IP / MAC / Nama..."
            class="w-full pl-9 pr-4 py-1.5 bg-white border border-slate-200 rounded-lg text-sm text-slate-900 placeholder-slate-400 focus:outline-none focus:border-blue-500 transition-colors"
          />
        </div>
      </div>

      <!-- Sessions Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead class="bg-slate-50 text-slate-500 text-xs uppercase tracking-wider font-semibold border-b border-slate-200">
            <tr>
              <th v-if="auth.role === 'superadmin'" class="px-5 py-3.5">Tenant</th>
              <th class="px-5 py-3.5">Pelanggan (CID)</th>
              <th class="px-5 py-3.5">IP Address & MAC</th>
              <th class="px-5 py-3.5">Waktu Mulai & Durasi</th>
              <th class="px-5 py-3.5">Traffic (Download / Upload)</th>
              <th class="px-5 py-3.5">Router NAS</th>
              <th class="px-5 py-3.5">Status</th>
              <th class="px-5 py-3.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-if="loading && sessions.length === 0">
              <td :colspan="auth.role === 'superadmin' ? 8 : 7" class="px-5 py-8 text-center text-slate-500">
                <RefreshCw class="w-5 h-5 animate-spin mx-auto mb-2 text-blue-600" />
                Memuat data sesi RADIUS...
              </td>
            </tr>
            <tr v-else-if="filteredSessions.length === 0">
              <td :colspan="auth.role === 'superadmin' ? 8 : 7" class="px-5 py-8 text-center text-slate-500">
                Tidak ada sesi yang cocok dengan kriteria pencarian.
              </td>
            </tr>
            <tr
              v-for="s in paginatedSessions"
              :key="s.radAcctId"
              class="hover:bg-slate-50/70 transition-colors"
            >
              <!-- Tenant -->
              <td v-if="auth.role === 'superadmin'" class="px-5 py-4 whitespace-nowrap">
                <span class="inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold bg-purple-50 text-purple-700 border border-purple-200">
                  {{ s.tenantName || 'Default Tenant' }}
                </span>
              </td>

              <!-- Customer -->
              <td class="px-5 py-4 whitespace-nowrap">
                <div class="font-semibold text-slate-900">{{ s.customerName }}</div>
                <div class="font-mono text-xs text-blue-600">CID: {{ s.username }}</div>
              </td>

              <!-- IP & MAC -->
              <td class="px-5 py-4 whitespace-nowrap">
                <div class="font-mono text-xs text-slate-700">{{ s.framedIpAddress || '-' }}</div>
                <div class="font-mono text-[11px] text-slate-400">MAC: {{ s.callingStationId || '-' }}</div>
              </td>

              <!-- Time & Duration -->
              <td class="px-5 py-4 whitespace-nowrap">
                <div class="text-xs text-slate-600">{{ s.acctStartTime }}</div>
                <div class="text-xs font-semibold text-emerald-600 mt-0.5">
                  ⏱ {{ formatDuration(s.acctSessionTime) }}
                </div>
              </td>

              <!-- Traffic -->
              <td class="px-5 py-4 whitespace-nowrap">
                <div class="text-xs text-blue-700 flex items-center gap-1 font-mono">
                  <Download class="w-3 h-3 text-blue-600" />
                  <span>{{ formatBytes(s.acctOutputOctets) }}</span>
                </div>
                <div class="text-xs text-indigo-700 flex items-center gap-1 font-mono mt-0.5">
                  <Upload class="w-3 h-3 text-indigo-600" />
                  <span>{{ formatBytes(s.acctInputOctets) }}</span>
                </div>
              </td>

              <!-- NAS -->
              <td class="px-5 py-4 whitespace-nowrap">
                <div class="text-xs font-mono text-slate-600">{{ s.nasIpAddress }}</div>
              </td>

              <!-- Status -->
              <td class="px-5 py-4 whitespace-nowrap">
                <span
                  v-if="s.isActive"
                  class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-bold bg-emerald-50 border border-emerald-200 text-emerald-700"
                >
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-ping"></span>
                  ONLINE
                </span>
                <span
                  v-else
                  class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-slate-100 border border-slate-200 text-slate-500"
                >
                  {{ s.terminateCause || 'Closed' }}
                </span>
              </td>

              <!-- Actions -->
              <td class="px-5 py-4 whitespace-nowrap text-right space-x-1.5">
                <button
                  @click="openDetail(s)"
                  class="p-1.5 text-slate-500 hover:text-blue-600 bg-slate-50 hover:bg-slate-100 rounded-lg border border-slate-200 transition-colors inline-flex"
                  title="Detail Sesi RADIUS"
                >
                  <Info class="w-4 h-4" />
                </button>

                <button
                  v-if="canKick && s.isActive"
                  @click="handleKick(s.username)"
                  :disabled="actionLoading"
                  class="px-2.5 py-1.5 text-xs font-semibold text-rose-700 hover:text-rose-800 bg-rose-50 hover:bg-rose-100 border border-rose-200 rounded-lg transition-colors inline-flex items-center gap-1"
                  title="Putuskan Sesi (Kick Session)"
                >
                  <UserX class="w-3.5 h-3.5" />
                  <span>Disconnect</span>
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <PaginationBar
        v-if="!loading"
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total-items="totalItems"
        :total-pages="totalPages"
      />
    </div>

    <!-- MODAL: DETAIL SESI RADIUS -->
    <div
      v-if="showDetailModal && selectedSession"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-lg w-full p-6 shadow-2xl space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-lg font-semibold text-slate-900 flex items-center gap-2">
            <Activity class="w-5 h-5 text-blue-600" />
            Detail Sesi RADIUS (radacct)
          </h3>
          <button @click="showDetailModal = false" class="text-slate-400 hover:text-slate-600">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="space-y-3 text-xs">
          <div class="grid grid-cols-2 gap-3 p-3 bg-slate-50 rounded-xl border border-slate-200">
            <div>
              <span class="text-slate-500 block">ID Pelanggan (CID):</span>
              <span class="font-mono font-bold text-blue-600 text-sm">{{ selectedSession.username }}</span>
            </div>
            <div>
              <span class="text-slate-500 block">Nama Pelanggan:</span>
              <span class="font-semibold text-slate-900 text-sm">{{ selectedSession.customerName }}</span>
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div class="p-2.5 bg-slate-50 rounded-lg border border-slate-200">
              <span class="text-slate-500 block">Framed IP Address:</span>
              <span class="font-mono text-slate-900 font-medium">{{ selectedSession.framedIpAddress || '-' }}</span>
            </div>
            <div class="p-2.5 bg-slate-50 rounded-lg border border-slate-200">
              <span class="text-slate-500 block">Calling Station ID (MAC):</span>
              <span class="font-mono text-slate-900 font-medium">{{ selectedSession.callingStationId || '-' }}</span>
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div class="p-2.5 bg-slate-50 rounded-lg border border-slate-200">
              <span class="text-slate-500 block">Acct-Session-ID:</span>
              <span class="font-mono text-slate-700 break-all">{{ selectedSession.acctSessionId }}</span>
            </div>
            <div class="p-2.5 bg-slate-50 rounded-lg border border-slate-200">
              <span class="text-slate-500 block">NAS Router IP:</span>
              <span class="font-mono text-slate-700">{{ selectedSession.nasIpAddress }}</span>
            </div>
          </div>

          <div class="grid grid-cols-3 gap-2 p-3 bg-slate-50 rounded-xl border border-slate-200">
            <div>
              <span class="text-slate-500 block">Download (Rx):</span>
              <span class="font-bold text-blue-600 text-sm">{{ formatBytes(selectedSession.acctOutputOctets) }}</span>
            </div>
            <div>
              <span class="text-slate-500 block">Upload (Tx):</span>
              <span class="font-bold text-indigo-600 text-sm">{{ formatBytes(selectedSession.acctInputOctets) }}</span>
            </div>
            <div>
              <span class="text-slate-500 block">Durasi Sesi:</span>
              <span class="font-bold text-emerald-600 text-sm">{{ formatDuration(selectedSession.acctSessionTime) }}</span>
            </div>
          </div>

          <div class="p-2.5 bg-slate-50 rounded-lg border border-slate-200 space-y-1">
            <div class="flex justify-between">
              <span class="text-slate-500">Waktu Mulai:</span>
              <span class="text-slate-700 font-mono">{{ selectedSession.acctStartTime }}</span>
            </div>
            <div v-if="selectedSession.acctStopTime" class="flex justify-between">
              <span class="text-slate-500">Waktu Selesai:</span>
              <span class="text-slate-700 font-mono">{{ selectedSession.acctStopTime }}</span>
            </div>
            <div v-if="selectedSession.terminateCause" class="flex justify-between">
              <span class="text-slate-500">Alasan Putus (Terminate Cause):</span>
              <span class="text-rose-600 font-medium">{{ selectedSession.terminateCause }}</span>
            </div>
          </div>
        </div>

        <div class="flex items-center justify-between pt-3 border-t border-slate-200">
          <button
            v-if="canKick && selectedSession.isActive"
            @click="handleKick(selectedSession.username); showDetailModal = false"
            class="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-xs font-semibold transition-colors flex items-center gap-1.5"
          >
            <UserX class="w-4 h-4" />
            Disconnect Sesi
          </button>
          <div v-else></div>

          <button
            type="button"
            @click="showDetailModal = false"
            class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-medium transition-colors"
          >
            Tutup
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
