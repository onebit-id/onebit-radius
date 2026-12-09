<script setup>
import { ref, onMounted, computed } from 'vue'
import {
  FileText,
  Search,
  Plus,
  RefreshCw,
  AlertTriangle,
  CheckCircle,
  CreditCard,
  Printer,
  Ban,
  Settings,
  DollarSign,
  User,
  Calendar,
  X,
  ShieldAlert,
  ArrowRight,
  Zap,
  MessageCircle,
  FileSpreadsheet
} from '@lucide/vue'
import Badge from '../../components/ui/Badge.vue'
import {
  list as listInvoices,
  getInvoice,
  create as createInvoice,
  pay as payInvoice,
  cancel as cancelInvoice,
  generateBatch,
  checkOverdue,
  getSettings,
  updateSettings,
  syncIsolirRules,
  sendWhatsapp
} from '../../api/invoices.js'
import { list as listUsers } from '../../api/pppoeUsers.js'
import { list as listPools } from '../../api/ipPools.js'
import OnlinePaymentModal from '../../components/payment/OnlinePaymentModal.vue'
import InvoiceDocument from '../../components/billing/InvoiceDocument.vue'
import RekapBulananModal from '../../components/billing/RekapBulananModal.vue'
import PaginationBar from '../../components/ui/PaginationBar.vue'
import { usePagination } from '../../composables/usePagination.js'
import { useAuthStore } from '../../stores/auth.js'
import { useToastStore } from '../../stores/toast.js'

const auth = useAuthStore()
const toast = useToastStore()

const invoices = ref([])
const users = ref([])
const loading = ref(true)
const actionLoading = ref(false)
const error = ref(null)
const successMessage = ref(null)

// Filters
const activeTab = ref('ALL') // ALL, UNPAID, OVERDUE, PAID, CANCELLED
const searchQuery = ref('')

// Modals state
const showCreateModal = ref(false)
const showPayModal = ref(false)
const showOnlinePayModal = ref(false)
const showPrintModal = ref(false)
const showSettingsModal = ref(false)
const showRekapModal = ref(false)

const selectedInvoice = ref(null)

function openOnlinePayModal(inv) {
  selectedInvoice.value = inv
  showOnlinePayModal.value = true
}

// Create Invoice Form
const createForm = ref({
  userId: '',
  amount: 0,
  periodStart: new Date().toISOString().slice(0, 10),
  periodEnd: new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10),
  dueDate: new Date(Date.now() + 5 * 86400000).toISOString().slice(0, 10),
  notes: ''
})

// Pay Invoice Form
const payForm = ref({
  paymentMethod: 'CASH',
  paymentReference: '',
  notes: ''
})

// Settings Form
const billingSettings = ref({
  autoIsolirEnabled: true,
  isolirGraceDays: 0,
  isolirPool: '',
  portalServerIP: ''
})
const pools = ref([])
const syncingRules = ref(false)

const canManage = computed(() => ['superadmin', 'tenant_admin', 'operator'].includes(auth.role))

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

const filteredInvoices = computed(() => {
  return invoices.value.filter((inv) => {
    const matchTab = activeTab.value === 'ALL' || inv.status === activeTab.value
    const q = searchQuery.value.toLowerCase().trim()
    const matchSearch =
      !q ||
      inv.invoiceNumber?.toLowerCase().includes(q) ||
      inv.customerName?.toLowerCase().includes(q) ||
      inv.username?.toLowerCase().includes(q) ||
      inv.profileName?.toLowerCase().includes(q)
    return matchTab && matchSearch
  })
})

const {
  currentPage,
  pageSize,
  totalItems,
  totalPages,
  paginatedItems: paginatedInvoices,
} = usePagination(filteredInvoices, 10)

// Metrics
const stats = computed(() => {
  let totalCount = invoices.value.length
  let unpaidCount = 0
  let unpaidTotal = 0
  let overdueCount = 0
  let overdueTotal = 0
  let paidCount = 0
  let paidTotal = 0

  for (const inv of invoices.value) {
    if (inv.status === 'UNPAID') {
      unpaidCount++
      unpaidTotal += inv.amount || 0
    } else if (inv.status === 'OVERDUE') {
      overdueCount++
      overdueTotal += inv.amount || 0
    } else if (inv.status === 'PAID') {
      paidCount++
      paidTotal += inv.amount || 0
    }
  }

  return {
    totalCount,
    unpaidCount,
    unpaidTotal,
    overdueCount,
    overdueTotal,
    paidCount,
    paidTotal
  }
})

async function loadData() {
  loading.value = true
  error.value = null
  try {
    const [invData, usrData, settingsData, poolsData] = await Promise.all([
      listInvoices(),
      listUsers(),
      getSettings().catch(() => ({ autoIsolirEnabled: true, isolirGraceDays: 0 })),
      listPools().catch(() => [])
    ])
    invoices.value = invData || []
    users.value = usrData || []
    pools.value = poolsData || []
    if (settingsData) {
      billingSettings.value = {
        autoIsolirEnabled: settingsData.autoIsolirEnabled ?? true,
        isolirGraceDays: settingsData.isolirGraceDays ?? 0,
        isolirPool: settingsData.isolirPool || '',
        portalServerIP: settingsData.portalServerIP || ''
      }
    }
  } catch (e) {
    error.value = e.message || 'Gagal memuat data tagihan'
  } finally {
    loading.value = false
  }
}

function handleUserSelectChange() {
  const u = users.value.find((usr) => String(usr.id) === String(createForm.value.userId))
  if (u) {
    // try to find price from profile if available or set default
    createForm.value.amount = u.price || 150000
  }
}

function openCreateModal() {
  if (users.value.length > 0) {
    createForm.value.userId = users.value[0].id
    handleUserSelectChange()
  }
  showCreateModal.value = true
}

async function handleCreateInvoice() {
  if (!createForm.value.userId) {
    alert('Pilih pelanggan terlebih dahulu')
    return
  }
  actionLoading.value = true
  try {
    await createInvoice({
      userId: Number(createForm.value.userId),
      amount: Number(createForm.value.amount),
      periodStart: createForm.value.periodStart,
      periodEnd: createForm.value.periodEnd,
      dueDate: createForm.value.dueDate,
      notes: createForm.value.notes
    })
    showCreateModal.value = false
    successMessage.value = 'Invoice berhasil dibuat!'
    setTimeout(() => (successMessage.value = null), 4000)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal membuat invoice')
  } finally {
    actionLoading.value = false
  }
}

function openPayModal(inv) {
  selectedInvoice.value = inv
  payForm.value = {
    paymentMethod: 'CASH',
    paymentReference: '',
    notes: ''
  }
  showPayModal.value = true
}

async function handlePaySubmit() {
  if (!selectedInvoice.value) return
  actionLoading.value = true
  try {
    await payInvoice(selectedInvoice.value.id, payForm.value)
    showPayModal.value = false
    successMessage.value = `Pembayaran tagihan ${selectedInvoice.value.invoiceNumber} berhasil dicatat!`
    setTimeout(() => (successMessage.value = null), 4000)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal memproses pembayaran')
  } finally {
    actionLoading.value = false
  }
}

async function handleCancelInvoice(inv) {
  if (!confirm(`Batalkan invoice ${inv.invoiceNumber}? Tindakan ini tidak dapat diurungkan.`)) {
    return
  }
  actionLoading.value = true
  try {
    await cancelInvoice(inv.id)
    successMessage.value = `Invoice ${inv.invoiceNumber} berhasil dibatalkan.`
    setTimeout(() => (successMessage.value = null), 4000)
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal membatalkan invoice')
  } finally {
    actionLoading.value = false
  }
}

// "Kirim WA": queues the invoice. It still respects the per-number rate limit,
// so it may go out a minute or more later, not instantly.
const sendingWaId = ref(null)
async function handleSendWhatsapp(inv) {
  sendingWaId.value = inv.id
  try {
    const res = await sendWhatsapp(inv.id)
    const ahead = Math.max((res?.pendingCount ?? 1) - 1, 0)
    toast.success(
      ahead > 0
        ? `Invoice ${inv.invoiceNumber} masuk antrean WhatsApp (${ahead} pesan lain sedang menunggu).`
        : `Invoice ${inv.invoiceNumber} masuk antrean WhatsApp dan akan segera dikirim.`
    )
  } catch (e) {
    toast.error(e.message || 'Gagal mengirim invoice via WhatsApp.')
  } finally {
    sendingWaId.value = null
  }
}

async function openPrintModal(inv) {
  selectedInvoice.value = inv
  showPrintModal.value = true
  try {
    const detail = await getInvoice(inv.id)
    if (selectedInvoice.value?.id === inv.id) {
      selectedInvoice.value = detail
    }
  } catch {
    // fallback to existing row data
  }
}

function triggerPrint() {
  window.print()
}

async function handleRunBatch() {
  if (!confirm('Jalankan generate tagihan bulanan otomatis untuk semua pelanggan aktif?')) return
  actionLoading.value = true
  try {
    const res = await generateBatch()
    alert(res.message || 'Proses generate tagihan selesai.')
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal menjalankan generate tagihan')
  } finally {
    actionLoading.value = false
  }
}

async function handleRunOverdueCheck() {
  if (!confirm('Periksa tagihan lewat jatuh tempo dan eksekusi isolir pelanggan otomatis?')) return
  actionLoading.value = true
  try {
    const res = await checkOverdue()
    alert(res.message || 'Pemeriksaan tagihan overdue selesai.')
    await loadData()
  } catch (e) {
    alert(e.message || 'Gagal memeriksa overdue')
  } finally {
    actionLoading.value = false
  }
}

async function handleSaveSettings() {
  actionLoading.value = true
  try {
    await updateSettings({
      autoIsolirEnabled: billingSettings.value.autoIsolirEnabled,
      isolirGraceDays: Number(billingSettings.value.isolirGraceDays),
      isolirPool: billingSettings.value.isolirPool || null,
      portalServerIP: billingSettings.value.portalServerIP || null
    })
    showSettingsModal.value = false
    successMessage.value = 'Pengaturan billing & isolir berhasil diperbarui!'
    setTimeout(() => (successMessage.value = null), 4000)
  } catch (e) {
    alert(e.message || 'Gagal memperbarui pengaturan')
  } finally {
    actionLoading.value = false
  }
}

async function handleSyncIsolirRules() {
  if (!billingSettings.value.portalServerIP) {
    alert('Harap masukkan Alamat IP Server Portal terlebih dahulu!')
    return
  }
  syncingRules.value = true
  try {
    // Save settings first so backend has latest values
    await updateSettings({
      autoIsolirEnabled: billingSettings.value.autoIsolirEnabled,
      isolirGraceDays: Number(billingSettings.value.isolirGraceDays),
      isolirPool: billingSettings.value.isolirPool || null,
      portalServerIP: billingSettings.value.portalServerIP || null
    })
    const res = await syncIsolirRules()
    alert(res.message || 'Rule isolir berhasil diterapkan ke MikroTik!')
  } catch (e) {
    alert(e.message || 'Gagal menerapkan rule isolir ke MikroTik')
  } finally {
    syncingRules.value = false
  }
}

onMounted(loadData)
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold text-slate-900 tracking-tight flex items-center gap-2.5">
          <FileText class="w-7 h-7 text-blue-600" />
          Tagihan & Billing
        </h1>
        <p class="text-sm text-slate-500 mt-1">
          Manajemen siklus anniversary invoice, kasir pelunasan, auto-isolir, dan riwayat pembayaran.
        </p>
      </div>

      <!-- Action Control Toolbar -->
      <div v-if="canManage" class="flex flex-wrap items-center gap-2 bg-white border border-slate-200 p-1.5 rounded-2xl shadow-sm w-fit">
        <button
          @click="showSettingsModal = true"
          class="inline-flex items-center gap-2 px-3 py-2 text-xs font-semibold text-slate-700 hover:text-slate-900 bg-slate-50 hover:bg-slate-100 border border-slate-200 rounded-xl transition-all h-9"
          title="Pengaturan Auto-Isolir"
        >
          <Settings class="w-3.5 h-3.5 text-slate-500" />
          <span>Pengaturan</span>
        </button>

        <button
          @click="showRekapModal = true"
          class="inline-flex items-center gap-2 px-3 py-2 text-xs font-semibold text-emerald-800 hover:text-emerald-900 bg-emerald-50 hover:bg-emerald-100 border border-emerald-200 rounded-xl transition-all h-9"
          title="Export rekap bulanan reseller ke Excel"
        >
          <FileSpreadsheet class="w-3.5 h-3.5 text-emerald-600" />
          <span>Rekap Bulanan</span>
        </button>

        <button
          @click="handleRunOverdueCheck"
          :disabled="actionLoading"
          class="inline-flex items-center gap-2 px-3 py-2 text-xs font-semibold text-amber-800 hover:text-amber-900 bg-amber-50 hover:bg-amber-100 border border-amber-200 rounded-xl transition-all disabled:opacity-50 h-9"
          title="Cek tagihan overdue & isolir otomatis"
        >
          <ShieldAlert class="w-3.5 h-3.5 text-amber-600" />
          <span>Eksekusi Isolir</span>
        </button>

        <button
          @click="handleRunBatch"
          :disabled="actionLoading"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-zinc-700 hover:bg-zinc-50 bg-white border border-zinc-200 rounded-md transition-colors disabled:opacity-50 h-8 cursor-pointer"
          title="Generate tagihan bulan ini"
        >
          <RefreshCw class="w-3.5 h-3.5 text-zinc-500" :class="{ 'animate-spin': actionLoading }" />
          <span>Siklus Tagihan</span>
        </button>

        <div class="h-4 w-px bg-zinc-200 mx-0.5 hidden sm:block"></div>

        <button
          @click="openCreateModal"
          class="inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs font-medium text-[var(--btn-primary-text)] bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] rounded-md transition-colors h-8 cursor-pointer"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>Buat Tagihan</span>
        </button>
      </div>
    </div>

    <!-- Alert Notifications -->
    <div v-if="successMessage" class="p-3 bg-emerald-50 border border-emerald-200 text-emerald-700 rounded-lg text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0 text-emerald-600" />
      <span>{{ successMessage }}</span>
    </div>
    <div v-if="error" class="p-3 bg-rose-50 border border-rose-200 text-rose-700 rounded-lg text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0 text-rose-600" />
      <span>{{ error }}</span>
    </div>

    <!-- Financial Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Total Tagihan</span>
          <FileText class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-2xl font-semibold text-zinc-900 mt-2 tabular-nums">{{ stats.totalCount }}</p>
        <p class="text-[11px] text-zinc-400 mt-1">Invoice terbit</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Belum Dibayar</span>
          <CreditCard class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-xl font-semibold text-amber-600 mt-2 truncate tabular-nums">{{ formatRupiah(stats.unpaidTotal) }}</p>
        <p class="text-[11px] text-zinc-500 mt-1 tabular-nums">{{ stats.unpaidCount }} invoice aktif</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Jatuh Tempo</span>
          <ShieldAlert class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-xl font-semibold text-rose-600 mt-2 truncate tabular-nums">{{ formatRupiah(stats.overdueTotal) }}</p>
        <p class="text-[11px] text-zinc-500 mt-1 tabular-nums">{{ stats.overdueCount }} pelanggan terisolir</p>
      </div>

      <div class="bg-white border border-zinc-200 rounded-lg p-4 flex flex-col justify-between">
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-zinc-500">Lunas Terkumpul</span>
          <CheckCircle class="w-4 h-4 text-zinc-400" :stroke-width="1.6" />
        </div>
        <p class="text-xl font-semibold text-emerald-600 mt-2 truncate tabular-nums">{{ formatRupiah(stats.paidTotal) }}</p>
        <p class="text-[11px] text-zinc-500 mt-1 tabular-nums">{{ stats.paidCount }} invoice lunas</p>
      </div>
    </div>

    <!-- Main Content Table Card -->
    <div class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
      <!-- Toolbar & Status Tabs -->
      <div class="p-3.5 border-b border-zinc-200 flex flex-col md:flex-row md:items-center justify-between gap-3">
        <div class="flex items-center gap-1 overflow-x-auto pb-1 md:pb-0 bg-zinc-100 p-1 rounded-md border border-zinc-200">
          <button
            v-for="tab in [
              { key: 'ALL', label: 'Semua' },
              { key: 'UNPAID', label: 'Belum Lunas' },
              { key: 'OVERDUE', label: 'Jatuh Tempo' },
              { key: 'PAID', label: 'Lunas' },
              { key: 'CANCELLED', label: 'Batal' }
            ]"
            :key="tab.key"
            @click="activeTab = tab.key"
            class="px-3 py-1 text-xs rounded-md transition-colors whitespace-nowrap cursor-pointer"
            :class="activeTab === tab.key ? 'bg-[var(--btn-primary-bg)] text-[var(--btn-primary-text)] font-medium' : 'text-zinc-600 hover:text-zinc-900'"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="relative w-full md:w-64">
          <Search class="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-zinc-400 pointer-events-none" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari No. Invoice / Pelanggan..."
            class="w-full h-8 pl-8 pr-3 bg-zinc-50 border border-zinc-200 rounded-md text-xs text-zinc-900 placeholder-zinc-400 outline-none focus:bg-white focus:border-[var(--color-onebit-primary)] transition-colors"
          />
        </div>
      </div>

      <!-- Invoices Table -->
      <div class="overflow-x-auto">
        <table class="w-full text-[13px] text-left">
          <thead class="bg-zinc-50 text-zinc-500 text-xs font-medium border-b border-zinc-200">
            <tr>
              <th v-if="auth.role === 'superadmin'" class="px-4 py-2.5">Tenant</th>
              <th class="px-4 py-2.5">Invoice</th>
              <th class="px-4 py-2.5">Pelanggan</th>
              <th class="px-4 py-2.5">Paket &amp; Periode</th>
              <th class="px-4 py-2.5">Jatuh Tempo</th>
              <th class="px-4 py-2.5 text-right">Nominal</th>
              <th class="px-4 py-2.5">Status</th>
              <th class="px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-zinc-100">
            <tr v-if="loading">
              <td :colspan="auth.role === 'superadmin' ? 8 : 7" class="px-4 py-8 text-center text-zinc-500 text-xs">
                <RefreshCw class="w-4 h-4 animate-spin mx-auto mb-2 text-zinc-500" />
                Memuat data tagihan...
              </td>
            </tr>
            <tr v-else-if="filteredInvoices.length === 0">
              <td :colspan="auth.role === 'superadmin' ? 8 : 7" class="px-4 py-8 text-center text-zinc-400 text-xs">
                Tidak ada tagihan yang cocok dengan filter.
              </td>
            </tr>
            <tr
              v-for="inv in paginatedInvoices"
              :key="inv.id"
              class="hover:bg-zinc-50 transition-colors"
            >
              <td v-if="auth.role === 'superadmin'" class="px-4 py-3 whitespace-nowrap">
                <span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-zinc-100 text-zinc-700 border border-zinc-200">
                  {{ inv.tenantName || 'Default Tenant' }}
                </span>
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <div class="font-mono text-xs font-semibold text-zinc-900">{{ inv.invoiceNumber }}</div>
                <div class="text-[11px] text-zinc-400">{{ inv.createdAt }}</div>
              </td>
              <td class="px-4 py-3">
                <div class="font-medium text-zinc-900">{{ inv.customerName || inv.username }}</div>
                <div class="text-[11px] text-zinc-500 font-mono">{{ inv.username }}{{ inv.phoneNumber ? ' • ' + inv.phoneNumber : '' }}</div>
              </td>
              <td class="px-4 py-3">
                <div class="text-zinc-800 text-xs font-medium">{{ inv.profileName || 'Default Paket' }}</div>
                <div class="text-[11px] text-zinc-500 tabular-nums">{{ inv.periodStart }} s/d {{ inv.periodEnd }}</div>
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <div class="text-xs tabular-nums" :class="inv.status === 'OVERDUE' ? 'text-rose-600 font-semibold' : 'text-zinc-600'">
                  {{ inv.dueDate }}
                </div>
                <div v-if="inv.paidAt" class="text-[11px] text-emerald-600 tabular-nums">Lunas: {{ inv.paidAt }}</div>
              </td>
              <td class="px-4 py-3 whitespace-nowrap text-right font-semibold text-zinc-900 tabular-nums">
                <div>{{ formatRupiah(inv.amount) }}</div>
                <div v-if="inv.ppnAmount > 0" class="text-[11px] font-normal text-zinc-500">
                  incl. PPN {{ inv.ppnRate }}% ({{ formatRupiah(inv.ppnAmount) }})
                </div>
              </td>
              <td class="px-5 py-4 whitespace-nowrap">
                <span
                  v-if="inv.status === 'PAID'"
                  class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-bold bg-emerald-50 border border-emerald-200 text-emerald-700"
                >
                  LUNAS
                </span>
                <span
                  v-else-if="inv.status === 'OVERDUE'"
                  class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-bold bg-rose-50 border border-rose-200 text-rose-700 animate-pulse"
                >
                  OVERDUE (ISOLIR)
                </span>
                <span
                  v-else-if="inv.status === 'UNPAID'"
                  class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-bold bg-amber-50 border border-amber-200 text-amber-700"
                >
                  BELUM BAYAR
                </span>
                <span
                  v-else
                  class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-bold bg-slate-100 border border-slate-200 text-slate-600"
                >
                  BATAL
                </span>
              </td>
              <td class="px-5 py-4 whitespace-nowrap text-right space-x-1.5">
                <!-- Action: Pay Online (QRIS / VA) -->
                <button
                  v-if="inv.status === 'UNPAID' || inv.status === 'OVERDUE'"
                  @click="openOnlinePayModal(inv)"
                  class="px-2.5 py-1.5 text-xs font-bold text-slate-900 bg-amber-400 hover:bg-amber-300 rounded-lg shadow-sm transition-colors inline-flex items-center gap-1"
                  title="Bayar Online (QRIS / Virtual Account)"
                >
                  <Zap class="w-3.5 h-3.5" />
                  <span>Online</span>
                </button>

                <!-- Action: Pay Manual Cash Desk -->
                <button
                  v-if="canManage && (inv.status === 'UNPAID' || inv.status === 'OVERDUE')"
                  @click="openPayModal(inv)"
                  class="px-2.5 py-1.5 text-xs font-bold text-white bg-emerald-600 hover:bg-emerald-500 rounded-lg shadow-sm transition-colors inline-flex items-center gap-1"
                  title="Bayar Manual / Kasir"
                >
                  <CreditCard class="w-3.5 h-3.5" />
                  <span>Kasir</span>
                </button>

                <!-- Action: Send via WhatsApp (queued, rate limited) -->
                <button
                  v-if="canManage && (inv.status === 'UNPAID' || inv.status === 'OVERDUE')"
                  :disabled="!inv.phoneNumber || sendingWaId === inv.id"
                  @click="handleSendWhatsapp(inv)"
                  class="p-1.5 text-emerald-600 hover:text-emerald-700 bg-emerald-50 hover:bg-emerald-100 rounded-lg border border-emerald-200 transition-colors inline-flex disabled:opacity-40 disabled:cursor-not-allowed"
                  :title="inv.phoneNumber ? 'Kirim invoice via WhatsApp' : 'Pelanggan belum punya nomor HP'"
                >
                  <MessageCircle class="w-4 h-4" :class="sendingWaId === inv.id ? 'animate-pulse' : ''" />
                </button>

                <!-- Action: Print / View Receipt -->
                <button
                  @click="openPrintModal(inv)"
                  class="p-1.5 text-slate-600 hover:text-slate-900 bg-slate-50 hover:bg-slate-100 rounded-lg border border-slate-200 transition-colors inline-flex"
                  title="Cetak Struk / Invoice"
                >
                  <Printer class="w-4 h-4" />
                </button>

                <!-- Action: Cancel -->
                <button
                  v-if="canManage && inv.status !== 'PAID' && inv.status !== 'CANCELLED'"
                  @click="handleCancelInvoice(inv)"
                  class="p-1.5 text-rose-500 hover:text-rose-700 hover:bg-rose-50 rounded-lg transition-colors inline-flex"
                  title="Batalkan Invoice"
                >
                  <Ban class="w-4 h-4" />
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

    <!-- MODAL: BUAT TAGIHAN MANUAL -->
    <div
      v-if="showCreateModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/40 backdrop-blur-sm"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-lg w-full p-6 shadow-2xl space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-lg font-bold text-slate-900 flex items-center gap-2">
            <Plus class="w-5 h-5 text-blue-600" />
            Buat Tagihan Manual
          </h3>
          <button @click="showCreateModal = false" class="text-slate-400 hover:text-slate-700">
            <X class="w-5 h-5" />
          </button>
        </div>

        <form @submit.prevent="handleCreateInvoice" class="space-y-4 text-sm">
          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Pilih Pelanggan PPPoE</label>
            <select
              v-model="createForm.userId"
              @change="handleUserSelectChange"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              required
            >
              <option v-for="u in users" :key="u.id" :value="u.id">
                {{ u.fullName || u.username }} (CID: {{ u.username }} - {{ u.profile }}) {{ u.tenantName ? `[${u.tenantName}]` : '' }}
              </option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Nominal Tagihan (Rp)</label>
            <input
              v-model.number="createForm.amount"
              type="number"
              min="0"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              required
            />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-semibold text-slate-700 mb-1">Periode Awal</label>
              <input
                v-model="createForm.periodStart"
                type="date"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
                required
              />
            </div>
            <div>
              <label class="block text-xs font-semibold text-slate-700 mb-1">Periode Akhir</label>
              <input
                v-model="createForm.periodEnd"
                type="date"
                class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
                required
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Tanggal Jatuh Tempo</label>
            <input
              v-model="createForm.dueDate"
              type="date"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              required
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Catatan (Opsional)</label>
            <textarea
              v-model="createForm.notes"
              rows="2"
              placeholder="Misal: Tagihan langganan bulan berjalan..."
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            ></textarea>
          </div>

          <div class="flex items-center justify-end gap-3 pt-3 border-t border-slate-200">
            <button
              type="button"
              @click="showCreateModal = false"
              class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-semibold transition-colors"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="actionLoading"
              class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-sm font-bold shadow-sm transition-colors disabled:opacity-50"
            >
              Simpan Tagihan
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL: BAYAR / KASIR PELUNASAN -->
    <div
      v-if="showPayModal && selectedInvoice"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/40 backdrop-blur-sm"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-md w-full p-6 shadow-2xl space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-lg font-bold text-slate-900 flex items-center gap-2">
            <CreditCard class="w-5 h-5 text-emerald-600" />
            Kasir Pelunasan Tagihan
          </h3>
          <button @click="showPayModal = false" class="text-slate-400 hover:text-slate-700">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="p-3.5 bg-slate-50 rounded-xl border border-slate-200 space-y-1.5 text-xs">
          <div class="flex justify-between">
            <span class="text-slate-500">No. Invoice:</span>
            <span class="font-mono text-slate-900 font-bold">{{ selectedInvoice.invoiceNumber }}</span>
          </div>
          <div class="flex justify-between">
            <span class="text-slate-500">Pelanggan:</span>
            <span class="text-slate-900 font-semibold">{{ selectedInvoice.customerName }} ({{ selectedInvoice.username }})</span>
          </div>
          <div class="flex justify-between">
            <span class="text-slate-500">Paket:</span>
            <span class="text-slate-700">{{ selectedInvoice.profileName }}</span>
          </div>
          <div class="flex justify-between pt-2 border-t border-slate-200 text-sm">
            <span class="text-slate-700 font-medium">Total Tagihan:</span>
            <span class="text-emerald-600 font-bold">{{ formatRupiah(selectedInvoice.amount) }}</span>
          </div>
        </div>

        <form @submit.prevent="handlePaySubmit" class="space-y-4 text-sm">
          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Metode Pembayaran</label>
            <select
              v-model="payForm.paymentMethod"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 transition-all"
              required
            >
              <option value="CASH">Tunai (Cash)</option>
              <option value="TRANSFER_BCA">Transfer Bank BCA</option>
              <option value="TRANSFER_BRI">Transfer Bank BRI</option>
              <option value="TRANSFER_MANDIRI">Transfer Bank Mandiri</option>
              <option value="QRIS">QRIS Statis / Dinamis</option>
              <option value="PAYMENT_GATEWAY">Midtrans / Xendit / Tripay</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">No. Referensi / Bukti Transfer</label>
            <input
              v-model="payForm.paymentReference"
              type="text"
              placeholder="Contoh: REF-202608-8823"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder:text-slate-400 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 transition-all"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">Catatan Kasir</label>
            <input
              v-model="payForm.notes"
              type="text"
              placeholder="Diterima oleh kasir..."
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder:text-slate-400 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 transition-all"
            />
          </div>

          <div class="p-3 bg-emerald-50 border border-emerald-200 rounded-xl text-xs text-emerald-800">
            💡 <strong>Otomatisasi:</strong> Jika pelanggan dalam status <em>Isolated</em>, pelunasan ini otomatis memulihkan akun ke status <strong>Active</strong> dan melepas daftar isolir di MikroTik via RADIUS CoA.
          </div>

          <div class="flex items-center justify-end gap-3 pt-3 border-t border-slate-200">
            <button
              type="button"
              @click="showPayModal = false"
              class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-semibold transition-colors"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="actionLoading"
              class="px-4 py-2 rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white text-sm font-bold shadow-sm transition-colors disabled:opacity-50"
            >
              Konfirmasi Pelunasan
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL: CETAK INVOICE A4 (PRINTABLE) -->
    <Teleport to="body">
      <div
        v-if="showPrintModal && selectedInvoice"
        class="print-modal-root fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/50 backdrop-blur-sm"
        @click.self="showPrintModal = false"
      >
        <div class="print-modal-card bg-slate-100 border border-slate-200 rounded-2xl max-w-4xl w-full max-h-[92vh] flex flex-col shadow-2xl overflow-hidden">
          <div class="flex items-center justify-between px-6 py-4 bg-white border-b border-slate-200 print:hidden">
            <h3 class="text-base font-bold text-slate-900 flex items-center gap-2">
              <Printer class="w-5 h-5 text-blue-600" />
              Pratinjau &amp; Cetak Invoice (A4)
            </h3>
            <button @click="showPrintModal = false" class="p-1 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100">
              <X class="w-5 h-5" />
            </button>
          </div>

          <!-- Scrollable A4 Preview -->
          <div class="print-modal-scroll p-4 sm:p-6 overflow-y-auto flex-1">
            <InvoiceDocument :invoice="selectedInvoice" />
          </div>

          <div class="flex items-center justify-end gap-3 px-6 py-4 bg-white border-t border-slate-200 print:hidden">
            <button
              type="button"
              @click="showPrintModal = false"
              class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-semibold transition-colors"
            >
              Tutup
            </button>
            <button
              type="button"
              @click="triggerPrint"
              class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-sm font-bold transition-colors flex items-center gap-1.5 shadow-sm"
            >
              <Printer class="w-4 h-4" />
              Cetak Invoice / PDF (A4)
            </button>
          </div>
        </div>
      </div>
    </Teleport>

    <!-- MODAL: PENGATURAN BILLING & ISOLIR -->
    <div
      v-if="showSettingsModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/40 backdrop-blur-sm"
    >
      <div class="bg-white border border-slate-200 rounded-2xl max-w-md w-full p-6 shadow-2xl space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-lg font-bold text-slate-900 flex items-center gap-2">
            <Settings class="w-5 h-5 text-blue-600" />
            Pengaturan Billing & Isolir Otomatis
          </h3>
          <button @click="showSettingsModal = false" class="text-slate-400 hover:text-slate-700">
            <X class="w-5 h-5" />
          </button>
        </div>

        <form @submit.prevent="handleSaveSettings" class="space-y-4 text-sm">
          <div class="flex items-center justify-between p-3.5 bg-slate-50 rounded-xl border border-slate-200">
            <div>
              <p class="font-bold text-slate-900 text-sm">Sistem Auto-Isolir</p>
              <p class="text-xs text-slate-500 mt-0.5">Otomatis isolir pelanggan saat invoice jatuh tempo</p>
            </div>
            <input
              v-model="billingSettings.autoIsolirEnabled"
              type="checkbox"
              class="w-5 h-5 rounded border-slate-300 text-blue-600 focus:ring-0 cursor-pointer"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">
              Masa Tenggang Isolir (Grace Period Hari)
            </label>
            <input
              v-model.number="billingSettings.isolirGraceDays"
              type="number"
              min="0"
              max="30"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              required
            />
            <p class="text-xs text-slate-500 mt-1">
              Jumlah hari toleransi setelah tanggal jatuh tempo sebelum isolir dieksekusi (0 = tepat di hari jatuh tempo).
            </p>
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">
              Pool Khusus Pelanggan Isolir
            </label>
            <select
              v-model="billingSettings.isolirPool"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all cursor-pointer"
            >
              <option value="">-- Tetap Gunakan Pool Asli Paket --</option>
              <option v-for="p in pools" :key="p.id" :value="p.name">
                {{ p.name }} ({{ p.rangeStart }} - {{ p.rangeEnd }})
              </option>
            </select>
            <p class="text-xs text-slate-500 mt-1">
              Saat pelanggan berstatus Isolated, RADIUS otomatis mengalihkan IP ke pool ini.
            </p>
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700 mb-1">
              Alamat IP Server Portal Landing Page
            </label>
            <input
              v-model="billingSettings.portalServerIP"
              type="text"
              placeholder="contoh: 192.168.1.10"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
            <p class="text-xs text-slate-500 mt-1">
              IP / host web portal isolir yang dapat dijangkau oleh router MikroTik untuk tujuan redirect port 80.
            </p>
          </div>

          <!-- SINKRONISASI KE MIKROTIK -->
          <div class="p-3.5 bg-blue-50/60 rounded-xl border border-blue-200 space-y-2">
            <div class="flex items-center justify-between">
              <div>
                <p class="font-bold text-slate-900 text-xs flex items-center gap-1.5">
                  <Zap class="w-4 h-4 text-amber-500" />
                  Otomasi Firewall MikroTik
                </p>
                <p class="text-[11px] text-slate-500 mt-0.5">
                  Pasang rule NAT redirect, filter DNS allow, dan blokir HTTPS di router.
                </p>
              </div>
              <button
                type="button"
                :disabled="syncingRules || !billingSettings.portalServerIP"
                @click="handleSyncIsolirRules"
                class="px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-700 text-white text-xs font-bold shadow-sm transition-all disabled:opacity-50 flex items-center gap-1 whitespace-nowrap"
              >
                <RefreshCw v-if="syncingRules" class="w-3.5 h-3.5 animate-spin" />
                <Zap v-else class="w-3.5 h-3.5" />
                <span>{{ syncingRules ? 'Menerapkan...' : 'Terapkan ke Router' }}</span>
              </button>
            </div>
          </div>

          <div class="flex items-center justify-end gap-3 pt-3 border-t border-slate-200">
            <button
              type="button"
              @click="showSettingsModal = false"
              class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-semibold transition-colors"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="actionLoading"
              class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-sm font-bold shadow-sm transition-colors disabled:opacity-50"
            >
              Simpan Pengaturan
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL: EXPORT REKAP BULANAN RESELLER -->
    <RekapBulananModal :show="showRekapModal" @close="showRekapModal = false" />

    <!-- MODAL: PEMBAYARAN ONLINE (QRIS / VA) -->
    <OnlinePaymentModal
      :show="showOnlinePayModal"
      :invoice="selectedInvoice"
      @close="showOnlinePayModal = false"
      @paid="loadData"
    />
  </div>
</template>
