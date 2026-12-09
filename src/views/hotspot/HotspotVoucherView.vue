<script setup>
import { ref, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import {
  Ticket,
  Plus,
  Printer,
  Trash2,
  RefreshCw,
  Search,
  CheckCircle,
  AlertTriangle,
  Zap,
  Clock,
  Wifi,
  DollarSign,
  Layers,
  FileText,
  X,
  UserX
} from '@lucide/vue'
import { list, listBatches, getStats, generate, remove, removeBatch, kick } from '../../api/hotspotVouchers.js'
import { list as listProfiles } from '../../api/hotspotProfiles.js'
import { useAuthStore } from '../../stores/auth.js'
import PaginationBar from '../../components/ui/PaginationBar.vue'
import { usePagination } from '../../composables/usePagination.js'

const auth = useAuthStore()
const router = useRouter()

const vouchers = ref([])
const batches = ref([])
const profiles = ref([])
const stats = ref({
  totalVouchers: 0,
  newVouchers: 0,
  activeVouchers: 0,
  expiredVouchers: 0,
  totalRevenue: 0
})

const loading = ref(true)
const actionLoading = ref(false)
const error = ref(null)
const successMessage = ref(null)

// Filters
const activeTab = ref('ALL') // ALL, NEW, ACTIVE, EXPIRED
const selectedBatch = ref('')
const selectedProfile = ref('')
const searchQuery = ref('')

// Modals
const showGenerateModal = ref(false)
const showThermalPrintModal = ref(false)
const showA4PrintModal = ref(false)

const singlePrintVoucher = ref(null)
const printBatchVouchers = ref([])

// Form Generate
const genForm = ref({
  profileId: '',
  count: 20,
  codeLength: 6,
  charType: 'uppercase', // numbers, lowercase, uppercase, alphanumeric
  prefix: '',
  userMode: 'user_equals_pass' // user_equals_pass, user_and_pass
})

const canManage = computed(() => ['superadmin', 'tenant_admin', 'operator'].includes(auth.role))

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

function formatDuration(seconds) {
  if (!seconds || seconds <= 0) return '24 Jam'
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  if (d > 0) return `${d} Hari`
  if (h > 0) return `${h} Jam`
  return `${m} Menit`
}

const filteredVouchers = computed(() => {
  return vouchers.value.filter((v) => {
    const matchTab = activeTab.value === 'ALL' || v.status === activeTab.value
    const matchBatch = !selectedBatch.value || v.batchId === selectedBatch.value
    const matchProfile = !selectedProfile.value || String(v.profileId) === String(selectedProfile.value)
    const q = searchQuery.value.toLowerCase().trim()
    const matchSearch =
      !q ||
      v.code?.toLowerCase().includes(q) ||
      v.batchId?.toLowerCase().includes(q) ||
      v.profileName?.toLowerCase().includes(q)

    return matchTab && matchBatch && matchProfile && matchSearch
  })
})

const {
  currentPage,
  pageSize,
  totalItems,
  totalPages,
  paginatedItems: paginatedVouchers,
} = usePagination(filteredVouchers, 10)

async function loadData() {
  loading.value = true
  error.value = null
  try {
    const [vData, bData, pData, sData] = await Promise.all([
      list({ status: activeTab.value, limit: 300 }),
      listBatches(),
      listProfiles(),
      getStats().catch(() => null)
    ])
    vouchers.value = vData || []
    batches.value = bData || []
    profiles.value = pData || []
    if (sData) stats.value = sData
    if (profiles.value.length > 0 && !genForm.value.profileId) {
      genForm.value.profileId = profiles.value[0].id
    }
  } catch (e) {
    error.value = e.message || 'Gagal memuat data voucher'
  } finally {
    loading.value = false
  }
}

async function handleGenerateSubmit() {
  if (!genForm.value.profileId) {
    alert('Pilih paket/profil voucher terlebih dahulu')
    return
  }
  actionLoading.value = true
  try {
    const res = await generate({
      profileId: Number(genForm.value.profileId),
      count: Number(genForm.value.count),
      codeLength: Number(genForm.value.codeLength),
      charType: genForm.value.charType,
      prefix: genForm.value.prefix,
      userMode: genForm.value.userMode
    })
    showGenerateModal.value = false
    successMessage.value = res.message || 'Voucher berhasil digenerate!'
    setTimeout(() => (successMessage.value = null), 4000)
    await loadData()

    // Auto open print modal for generated batch
    if (res.batchId && confirm(`Batch ${res.batchId} selesai dibuat. Apakah Anda ingin langsung mencetak lembaran voucher ini?`)) {
      openBatchA4Print(res.batchId)
    }
  } catch (e) {
    alert(e.message || 'Gagal generate voucher')
  } finally {
    actionLoading.value = false
  }
}

async function handleDeleteVoucher(v) {
  if (!confirm(`Hapus voucher ${v.code}?`)) return
  actionLoading.value = true
  try {
    await remove(v.id)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal menghapus voucher')
  } finally {
    actionLoading.value = false
  }
}

async function handleDeleteBatch(batchId) {
  if (!confirm(`Hapus SELURUH voucher dalam batch ${batchId}? Tindakan ini tidak dapat diurungkan.`)) return
  actionLoading.value = true
  try {
    const res = await removeBatch(batchId)
    alert(res.message || 'Batch berhasil dihapus')
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal menghapus batch')
  } finally {
    actionLoading.value = false
  }
}

async function handleKickVoucher(code) {
  if (!confirm(`Putuskan sesi voucher ${code}?`)) return
  actionLoading.value = true
  try {
    await kick(code)
    alert(`Sesi voucher ${code} berhasil diputuskan`)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal memutuskan sesi')
  } finally {
    actionLoading.value = false
  }
}

function openSingleThermalPrint(v) {
  singlePrintVoucher.value = v
  showThermalPrintModal.value = true
}

function openBatchA4Print(batchId) {
  const targetBatch = batchId || selectedBatch.value
  if (!targetBatch) {
    printBatchVouchers.value = filteredVouchers.value
  } else {
    printBatchVouchers.value = vouchers.value.filter((v) => v.batchId === targetBatch)
  }
  showA4PrintModal.value = true
}

function triggerPrint() {
  window.print()
}

onMounted(loadData)
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">
          Voucher Hotspot
        </h1>
        <p class="text-xs text-zinc-500 mt-0.5">
          Pembuatan batch voucher, cetak thermal / A4, dan manajemen kuota hotspot.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          @click="openBatchA4Print(selectedBatch)"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-zinc-700 bg-white hover:bg-zinc-50 border border-zinc-200 rounded-md transition-colors cursor-pointer"
          title="Cetak Lembaran A4 Voucher"
        >
          <Printer class="w-3.5 h-3.5 text-zinc-500" />
          <span>Cetak Lembaran A4</span>
        </button>

        <button
          v-if="canManage"
          @click="showGenerateModal = true"
          class="inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs font-medium text-[var(--btn-primary-text)] bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] rounded-md transition-colors cursor-pointer"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>Generate Batch</span>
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
          <span class="text-xs font-medium text-zinc-500">Total Voucher</span>
          <Ticket class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ stats.totalVouchers }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Tersimpan di database</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Siap Dijual</span>
          <CheckCircle class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-emerald-600 mt-2 tabular-nums">{{ stats.newVouchers }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Belum diaktifkan</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Sedang Aktif</span>
          <Zap class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-amber-600 mt-2 tabular-nums">{{ stats.activeVouchers }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Pengguna online / berjalan</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Estimasi Omzet</span>
          <DollarSign class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ formatRupiah(stats.totalRevenue) }}</p>
        <p class="text-[11px] text-zinc-400 mt-1 tabular-nums">{{ stats.expiredVouchers }} voucher kadaluarsa</p>
      </div>
    </div>

    <!-- Main Content Card -->
    <div class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <!-- Toolbar & Filters -->
      <div class="p-3.5 border-b border-zinc-200 flex flex-col lg:flex-row lg:items-center justify-between gap-3">
        <div class="flex items-center gap-1 overflow-x-auto pb-1 lg:pb-0">
          <button
            v-for="tab in [
              { key: 'ALL', label: 'Semua' },
              { key: 'NEW', label: 'Siap Jual' },
              { key: 'ACTIVE', label: 'Aktif' },
              { key: 'EXPIRED', label: 'Kadaluarsa' }
            ]"
            :key="tab.key"
            @click="activeTab = tab.key; loadData()"
            class="px-3 py-1.5 text-xs font-medium rounded-md transition-colors whitespace-nowrap cursor-pointer"
            :class="activeTab === tab.key ? 'bg-[var(--btn-primary-bg)] text-[var(--btn-primary-text)]' : 'bg-zinc-100 text-zinc-600 hover:bg-zinc-200'"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2.5">
          <!-- Batch Filter -->
          <select
            v-model="selectedBatch"
            class="bg-white border border-slate-200 rounded-lg text-xs text-slate-700 px-3 py-1.5 focus:outline-none focus:border-blue-500 shadow-sm"
          >
            <option value="">Semua Batch Cetak</option>
            <option v-for="b in batches" :key="b.batchId" :value="b.batchId">
              {{ b.batchId }} ({{ b.count }} pcs - {{ b.profileName }})
            </option>
          </select>

          <!-- Profile Filter -->
          <select
            v-model="selectedProfile"
            class="bg-white border border-slate-200 rounded-lg text-xs text-slate-700 px-3 py-1.5 focus:outline-none focus:border-blue-500 shadow-sm"
          >
            <option value="">Semua Paket</option>
            <option v-for="p in profiles" :key="p.id" :value="p.id">
              {{ p.name }} ({{ formatRupiah(p.price) }})
            </option>
          </select>

          <!-- Search -->
          <div class="relative w-full sm:w-56">
            <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-slate-400 pointer-events-none" />
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Cari Kode Voucher..."
              class="w-full pl-9 pr-3 py-1.5 bg-white border border-slate-200 rounded-lg text-xs text-slate-900 placeholder-slate-400 focus:outline-none focus:border-blue-500 transition-colors shadow-sm"
            />
          </div>
        </div>
      </div>

      <!-- Vouchers Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead class="bg-slate-50 text-slate-500 text-xs uppercase tracking-wider font-semibold border-b border-slate-200">
            <tr>
              <th v-if="auth.role === 'superadmin'" class="px-5 py-3.5">Tenant</th>
              <th class="px-5 py-3.5">Kode Voucher</th>
              <th class="px-5 py-3.5">Password</th>
              <th class="px-5 py-3.5">Paket Profil</th>
              <th class="px-5 py-3.5">Harga</th>
              <th class="px-5 py-3.5">Batch ID</th>
              <th class="px-5 py-3.5">Status</th>
              <th class="px-5 py-3.5">Masa Aktif / Kadaluarsa</th>
              <th class="px-5 py-3.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-if="loading && vouchers.length === 0">
              <td :colspan="auth.role === 'superadmin' ? 9 : 8" class="px-5 py-8 text-center text-slate-500">
                <RefreshCw class="w-5 h-5 animate-spin mx-auto mb-2 text-blue-600" />
                Memuat data voucher...
              </td>
            </tr>
            <tr v-else-if="filteredVouchers.length === 0">
              <td :colspan="auth.role === 'superadmin' ? 9 : 8" class="px-5 py-8 text-center text-slate-500">
                Tidak ada voucher yang sesuai dengan filter.
              </td>
            </tr>
            <tr
              v-for="v in paginatedVouchers"
              :key="v.id"
              class="hover:bg-slate-50/70 transition-colors"
            >
              <td v-if="auth.role === 'superadmin'" class="px-5 py-3.5 whitespace-nowrap">
                <span class="inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold bg-purple-50 text-purple-700 border border-purple-200">
                  {{ v.tenantName || 'Default Tenant' }}
                </span>
              </td>
              <!-- Code -->
              <td class="px-5 py-3.5 whitespace-nowrap">
                <div class="font-mono text-sm font-bold text-amber-700 bg-amber-50 px-2 py-0.5 rounded border border-amber-200 inline-block">
                  {{ v.code }}
                </div>
              </td>

              <!-- Password -->
              <td class="px-5 py-3.5 whitespace-nowrap font-mono text-xs text-slate-600">
                {{ v.password === v.code ? '(Sama dg Kode)' : v.password }}
              </td>

              <!-- Profile -->
              <td class="px-5 py-3.5 whitespace-nowrap">
                <div class="font-medium text-slate-900">{{ v.profileName || 'Hotspot Profile' }}</div>
                <div class="text-[11px] text-slate-500">{{ v.rateLimit }} • {{ formatDuration(v.validitySeconds) }}</div>
              </td>

              <!-- Price -->
              <td class="px-5 py-3.5 whitespace-nowrap font-bold text-slate-900">
                {{ formatRupiah(v.price) }}
              </td>

              <!-- Batch ID -->
              <td class="px-5 py-3.5 whitespace-nowrap font-mono text-xs text-slate-500">
                {{ v.batchId || '-' }}
              </td>

              <!-- Status -->
              <td class="px-5 py-3.5 whitespace-nowrap">
                <span
                  v-if="v.status === 'NEW'"
                  class="inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold bg-blue-50 border border-blue-200 text-blue-700"
                >
                  SIAP JUAL
                </span>
                <span
                  v-else-if="v.status === 'ACTIVE'"
                  class="inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold bg-emerald-50 border border-emerald-200 text-emerald-700 animate-pulse"
                >
                  AKTIF
                </span>
                <span
                  v-else
                  class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-slate-100 border border-slate-200 text-slate-500"
                >
                  EXPIRED
                </span>
              </td>

              <!-- Expires -->
              <td class="px-5 py-3.5 whitespace-nowrap text-xs text-slate-600">
                <div v-if="v.expiresAt">{{ v.expiresAt }}</div>
                <div v-else-if="v.firstLogin">Aktif: {{ v.firstLogin }}</div>
                <div v-else class="text-slate-400">Belum Login</div>
              </td>

              <!-- Actions -->
              <td class="px-5 py-3.5 whitespace-nowrap text-right space-x-1.5">
                <!-- Action: Print Thermal -->
                <button
                  @click="openSingleThermalPrint(v)"
                  class="p-1.5 text-slate-500 hover:text-amber-600 bg-slate-50 hover:bg-slate-100 rounded-lg border border-slate-200 transition-colors inline-flex"
                  title="Cetak Struk Thermal 58mm"
                >
                  <Printer class="w-4 h-4 text-amber-500" />
                </button>

                <!-- Action: Kick (if active) -->
                <button
                  v-if="canManage && v.status === 'ACTIVE'"
                  @click="handleKickVoucher(v.code)"
                  class="p-1.5 text-rose-600 hover:text-rose-700 hover:bg-rose-50 rounded-lg transition-colors inline-flex"
                  title="Putuskan Sesi Aktif"
                >
                  <UserX class="w-4 h-4" />
                </button>

                <!-- Action: Delete -->
                <button
                  v-if="canManage"
                  @click="handleDeleteVoucher(v)"
                  class="p-1.5 text-rose-600 hover:text-rose-700 hover:bg-rose-50 rounded-lg transition-colors inline-flex"
                  title="Hapus Voucher"
                >
                  <Trash2 class="w-4 h-4" />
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

    <!-- MODAL: GENERATE VOUCHER BATCH -->
    <div
      v-if="showGenerateModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-lg w-full p-6 shadow-2xl space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-lg font-semibold text-slate-900 flex items-center gap-2">
            <Ticket class="w-5 h-5 text-amber-500" />
            Generate Batch Voucher Hotspot
          </h3>
          <button @click="showGenerateModal = false" class="text-slate-400 hover:text-slate-600">
            <X class="w-5 h-5" />
          </button>
        </div>

        <form @submit.prevent="handleGenerateSubmit" class="space-y-4 text-sm">
          <div>
            <label class="block text-xs font-medium text-slate-700 mb-1">Pilih Paket Profil Hotspot</label>
            <select
              v-model="genForm.profileId"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
              required
            >
              <option v-for="p in profiles" :key="p.id" :value="p.id">
                {{ p.name }} ({{ formatRupiah(p.price) }} - {{ p.rateLimit }} - {{ formatDuration(p.validitySeconds) }})
              </option>
            </select>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-medium text-slate-700 mb-1">Jumlah Voucher</label>
              <input
                v-model.number="genForm.count"
                type="number"
                min="1"
                max="500"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
                required
              />
            </div>

            <div>
              <label class="block text-xs font-medium text-slate-700 mb-1">Panjang Karakter Kode</label>
              <input
                v-model.number="genForm.codeLength"
                type="number"
                min="3"
                max="12"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
                required
              />
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-medium text-slate-700 mb-1">Tipe Karakter Kode</label>
              <select
                v-model="genForm.charType"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
              >
                <option value="uppercase">Huruf Besar + Angka (ABC234)</option>
                <option value="lowercase">Huruf Kecil + Angka (abc234)</option>
                <option value="numbers">Angka Saja (829314)</option>
                <option value="alphanumeric">Campuran (aB3xK9)</option>
              </select>
            </div>

            <div>
              <label class="block text-xs font-medium text-slate-700 mb-1">Awalan / Prefix (Opsional)</label>
              <input
                v-model="genForm.prefix"
                type="text"
                placeholder="Misal: VIP-"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-slate-700 mb-1">Mode Login Hotspot</label>
            <select
              v-model="genForm.userMode"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 focus:outline-none focus:border-blue-500"
            >
              <option value="user_equals_pass">Username = Password (Cukup input 1 kolom kode)</option>
              <option value="user_and_pass">Username & Password Berbeda (2 kolom)</option>
            </select>
          </div>

          <div class="flex items-center justify-end gap-3 pt-3 border-t border-slate-200">
            <button
              type="button"
              @click="showGenerateModal = false"
              class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-medium transition-colors"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="actionLoading"
              class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-700 text-white font-semibold text-sm transition-colors disabled:opacity-50"
            >
              Generate Sekarang
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL: CETAK STRUK THERMAL POS (58mm / 80mm) -->
    <div
      v-if="showThermalPrintModal && singlePrintVoucher"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm print:p-0 print:bg-white"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-sm w-full p-6 shadow-2xl space-y-4 print:border-none print:shadow-none print:p-0 print:bg-white print:text-black">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3 print:hidden">
          <h3 class="text-lg font-semibold text-slate-900 flex items-center gap-2">
            <Printer class="w-5 h-5 text-amber-500" />
            Cetak Struk Thermal
          </h3>
          <button @click="showThermalPrintModal = false" class="text-slate-400 hover:text-slate-600">
            <X class="w-5 h-5" />
          </button>
        </div>

        <!-- Thermal Receipt Container -->
        <div class="bg-white text-slate-900 p-5 rounded-xl border border-slate-200 font-mono text-xs space-y-3 print:border-none print:p-2" style="max-width: 58mm; margin: 0 auto;">
          <div class="text-center border-b border-dashed border-slate-300 pb-2">
            <h2 class="font-bold text-sm text-slate-900 tracking-wider">ONEBIT HOTSPOT</h2>
            <p class="text-[10px] text-slate-600">VOUCHER INTERNET WIFI</p>
          </div>

          <div class="space-y-1 text-[11px]">
            <div class="flex justify-between">
              <span class="text-slate-500">Paket:</span>
              <span class="font-bold">{{ singlePrintVoucher.profileName }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-slate-500">Durasi:</span>
              <span class="font-bold">{{ formatDuration(singlePrintVoucher.validitySeconds) }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-slate-500">Kecepatan:</span>
              <span>{{ singlePrintVoucher.rateLimit }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-slate-500">Harga:</span>
              <span class="font-bold text-xs">{{ formatRupiah(singlePrintVoucher.price) }}</span>
            </div>
          </div>

          <!-- Code Box -->
          <div class="border-2 border-dashed border-slate-900 p-2.5 text-center my-2 rounded bg-slate-50">
            <span class="text-[10px] text-slate-500 uppercase block">Kode Voucher</span>
            <span class="font-bold text-base tracking-widest text-slate-950 block mt-0.5">
              {{ singlePrintVoucher.code }}
            </span>
            <div v-if="singlePrintVoucher.password !== singlePrintVoucher.code" class="mt-1 pt-1 border-t border-slate-200 text-[10px]">
              Pass: <strong>{{ singlePrintVoucher.password }}</strong>
            </div>
          </div>

          <div class="text-center text-[9px] text-slate-500 space-y-0.5 border-t border-dashed border-slate-300 pt-2">
            <p>1. Hubungkan WiFi ke SSID Hotspot</p>
            <p>2. Buka browser & masukkan Kode</p>
            <p class="pt-1 text-[8px] text-slate-400">Terima kasih atas kunjungan Anda!</p>
          </div>
        </div>

        <div class="flex items-center justify-end gap-3 print:hidden">
          <button
            type="button"
            @click="showThermalPrintModal = false"
            class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-medium transition-colors"
          >
            Tutup
          </button>
          <button
            type="button"
            @click="triggerPrint"
            class="px-4 py-2 rounded-lg bg-amber-500 hover:bg-amber-600 text-slate-950 font-bold text-xs transition-colors flex items-center gap-1.5 shadow-sm"
          >
            <Printer class="w-4 h-4" />
            Cetak Struk POS
          </button>
        </div>
      </div>
    </div>

    <!-- MODAL: CETAK LEMBARAN A4 (VOUCHER SHEET GRID) -->
    <div
      v-if="showA4PrintModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm print:p-0 print:bg-white"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-4xl w-full p-6 shadow-2xl space-y-4 print:border-none print:shadow-none print:p-0 print:bg-white print:text-black">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3 print:hidden">
          <div>
            <h3 class="text-lg font-semibold text-slate-900 flex items-center gap-2">
              <Printer class="w-5 h-5 text-blue-600" />
              Cetak Lembaran Voucher A4 ({{ printBatchVouchers.length }} Voucher)
            </h3>
            <p class="text-xs text-slate-500 mt-0.5">Template grid voucher siap gunting untuk konter / reseller.</p>
          </div>
          <button @click="showA4PrintModal = false" class="text-slate-400 hover:text-slate-600">
            <X class="w-5 h-5" />
          </button>
        </div>

        <!-- A4 Printable Sheet Grid Container -->
        <div class="bg-white text-slate-900 p-6 rounded-xl border border-slate-200 max-h-[70vh] overflow-y-auto print:max-h-none print:overflow-visible print:border-none print:p-0">
          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-3">
            <div
              v-for="v in printBatchVouchers"
              :key="v.id"
              class="border border-dashed border-slate-400 p-2.5 rounded-lg text-center font-sans space-y-1.5 bg-slate-50/60"
            >
              <div class="border-b border-slate-200 pb-1">
                <span class="font-bold text-[11px] text-slate-900 tracking-wider block">ONEBIT WIFI</span>
                <span class="text-[9px] text-slate-500 block">{{ v.profileName }} ({{ formatDuration(v.validitySeconds) }})</span>
              </div>

              <div class="bg-white border border-slate-300 py-1.5 px-1 rounded shadow-sm">
                <span class="text-[8px] text-slate-400 block uppercase">Kode Voucher</span>
                <span class="font-mono font-bold text-sm tracking-wider text-slate-950 block">
                  {{ v.code }}
                </span>
                <span v-if="v.password !== v.code" class="text-[9px] font-mono text-slate-600 block">
                  Pass: {{ v.password }}
                </span>
              </div>

              <div class="flex justify-between items-center text-[9px] text-slate-600 px-1 pt-0.5">
                <span>Speed: {{ v.rateLimit }}</span>
                <span class="font-bold text-slate-900">{{ formatRupiah(v.price) }}</span>
              </div>
            </div>
          </div>
        </div>

        <div class="flex items-center justify-end gap-3 print:hidden">
          <button
            type="button"
            @click="showA4PrintModal = false"
            class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-medium transition-colors"
          >
            Tutup
          </button>
          <button
            type="button"
            @click="triggerPrint"
            class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-700 text-white font-semibold text-xs transition-colors flex items-center gap-1.5 shadow-sm"
          >
            <Printer class="w-4 h-4" />
            Cetak Dokumen A4 / PDF
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
