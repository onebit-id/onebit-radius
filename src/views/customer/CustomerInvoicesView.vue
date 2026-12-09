<script setup>
import { ref, computed, onMounted } from 'vue'
import {
  FileText,
  Search,
  RefreshCw,
  QrCode,
  Receipt,
  AlertCircle,
  CheckCircle2,
  Printer,
  X,
  CreditCard,
  Calendar,
  Filter
} from '@lucide/vue'
import { getCustomerInvoices, getCustomerInvoice } from '../../api/customer.js'
import OnlinePaymentModal from '../../components/payment/OnlinePaymentModal.vue'
import InvoiceDocument from '../../components/billing/InvoiceDocument.vue'
import PaginationBar from '../../components/ui/PaginationBar.vue'
import { usePagination } from '../../composables/usePagination.js'

const invoices = ref([])
const loading = ref(true)
const error = ref(null)
const statusFilter = ref('ALL') // 'ALL', 'UNPAID', 'PAID'
const searchQuery = ref('')

// Payment Modal
const showPaymentModal = ref(false)
const selectedInvoice = ref(null)

// Receipt Modal
const showReceiptModal = ref(false)
const receiptInvoice = ref(null)

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

async function loadInvoices() {
  loading.value = true
  error.value = null
  try {
    const res = await getCustomerInvoices()
    invoices.value = res || []
  } catch (e) {
    error.value = e.message || 'Gagal memuat daftar tagihan'
  } finally {
    loading.value = false
  }
}

const filteredInvoices = computed(() => {
  return invoices.value.filter((inv) => {
    // Filter status
    if (statusFilter.value === 'UNPAID') {
      if (inv.status !== 'UNPAID' && inv.status !== 'OVERDUE') return false
    } else if (statusFilter.value === 'PAID') {
      if (inv.status !== 'PAID') return false
    }

    // Filter search
    if (searchQuery.value.trim()) {
      const q = searchQuery.value.toLowerCase()
      const matchNum = inv.invoiceNumber?.toLowerCase().includes(q)
      const matchPeriod = `${inv.periodStart} ${inv.periodEnd}`.toLowerCase().includes(q)
      const matchDue = inv.dueDate?.toLowerCase().includes(q)
      if (!matchNum && !matchPeriod && !matchDue) return false
    }

    return true
  })
})

const {
  currentPage,
  pageSize,
  totalItems,
  totalPages,
  paginatedItems: paginatedInvoices,
} = usePagination(filteredInvoices, 10)

const totalUnpaid = computed(() => {
  return invoices.value
    .filter((inv) => inv.status === 'UNPAID' || inv.status === 'OVERDUE')
    .reduce((acc, curr) => acc + (curr.amount || 0), 0)
})

const unpaidCount = computed(() => {
  return invoices.value.filter((inv) => inv.status === 'UNPAID' || inv.status === 'OVERDUE').length
})

function openPay(inv) {
  selectedInvoice.value = inv
  showPaymentModal.value = true
}

async function openReceipt(inv) {
  receiptInvoice.value = inv
  showReceiptModal.value = true
  try {
    const detail = await getCustomerInvoice(inv.id)
    if (receiptInvoice.value?.id === inv.id) {
      receiptInvoice.value = detail
    }
  } catch {
    // fallback to existing row data
  }
}

function onPaymentSuccess() {
  loadInvoices()
}

function printReceipt() {
  window.print()
}

onMounted(loadInvoices)
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
      <div>
        <h1 class="text-xl sm:text-2xl font-bold text-slate-900 dark:text-white tracking-tight flex items-center gap-2.5">
          <FileText class="w-6 h-6 text-blue-600 dark:text-blue-400" />
          <span>Riwayat & Tagihan Anda</span>
        </h1>
        <p class="text-xs sm:text-sm text-slate-500 dark:text-slate-400 mt-1">
          Daftar seluruh tagihan langganan internet PPPoE dan status pembayarannya.
        </p>
      </div>

      <button
        @click="loadInvoices"
        class="inline-flex items-center gap-2 self-start sm:self-auto px-3.5 py-1.5 bg-white dark:bg-[#0F1520] hover:bg-slate-50 dark:hover:bg-slate-800/80 border border-slate-200 dark:border-slate-400/[0.12] text-slate-700 dark:text-slate-200 rounded-xl text-xs font-semibold shadow-sm transition-colors cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        <span>Muat Ulang</span>
      </button>
    </div>

    <!-- Outstanding Alert banner if any unpaid -->
    <div
      v-if="unpaidCount > 0"
      class="p-4 sm:p-5 bg-amber-50/70 dark:bg-amber-950/20 border border-amber-200 dark:border-amber-500/30 rounded-lg flex flex-col sm:flex-row sm:items-center justify-between gap-3 transition-colors"
    >
      <div class="flex items-center gap-3">
        <div class="p-2.5 bg-amber-100 dark:bg-amber-950/60 text-amber-700 dark:text-amber-400 border border-amber-200 dark:border-amber-800 rounded-xl shrink-0">
          <CreditCard class="w-5 h-5" />
        </div>
        <div>
          <h2 class="text-sm font-bold text-slate-900 dark:text-white">
            Anda Memiliki {{ unpaidCount }} Tagihan Menunggu Pembayaran
          </h2>
          <p class="text-xs text-slate-600 dark:text-slate-400">
            Total tertunggak: <span class="font-bold text-amber-600 dark:text-amber-400 text-sm">{{ formatRupiah(totalUnpaid) }}</span>
          </p>
        </div>
      </div>
      <button
        v-if="filteredInvoices.find(i => i.status === 'UNPAID' || i.status === 'OVERDUE')"
        @click="openPay(filteredInvoices.find(i => i.status === 'UNPAID' || i.status === 'OVERDUE'))"
        class="px-4 py-2 bg-amber-500 hover:bg-amber-400 text-slate-950 font-bold rounded-xl text-xs transition-colors flex items-center gap-1.5 shrink-0 self-start sm:self-auto shadow-sm cursor-pointer"
      >
        <QrCode class="w-4 h-4" />
        <span>Bayar Tagihan Sekarang</span>
      </button>
    </div>

    <!-- Filter & Search Controls -->
    <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-4 flex flex-col sm:flex-row items-center justify-between gap-3 shadow-sm transition-colors">
      <!-- Status Tabs -->
      <div class="flex items-center gap-1.5 bg-slate-100 dark:bg-[#161E2E] p-1 rounded-xl border border-slate-200 dark:border-slate-400/[0.08] w-full sm:w-auto">
        <button
          @click="statusFilter = 'ALL'"
          class="flex-1 sm:flex-none px-3.5 py-1.5 rounded-lg text-xs font-semibold transition-colors cursor-pointer"
          :class="statusFilter === 'ALL' ? 'bg-blue-600 text-white shadow-sm' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'"
        >
          Semua ({{ invoices.length }})
        </button>
        <button
          @click="statusFilter = 'UNPAID'"
          class="flex-1 sm:flex-none px-3.5 py-1.5 rounded-lg text-xs font-semibold transition-colors cursor-pointer"
          :class="statusFilter === 'UNPAID' ? 'bg-amber-500 text-slate-950 font-bold shadow-sm' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'"
        >
          Belum Bayar ({{ unpaidCount }})
        </button>
        <button
          @click="statusFilter = 'PAID'"
          class="flex-1 sm:flex-none px-3.5 py-1.5 rounded-lg text-xs font-semibold transition-colors cursor-pointer"
          :class="statusFilter === 'PAID' ? 'bg-emerald-600 text-white shadow-sm' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'"
        >
          Lunas ({{ invoices.filter(i => i.status === 'PAID').length }})
        </button>
      </div>

      <!-- Search Input -->
      <div class="relative w-full sm:w-64">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-slate-400 dark:text-slate-500" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Cari no. invoice..."
          class="w-full bg-white dark:bg-[#090D14] border border-slate-300 dark:border-slate-400/[0.12] rounded-xl pl-9 pr-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
        />
      </div>
    </div>

    <!-- Loading State -->
    <div v-if="loading" class="py-16 text-center text-slate-500 dark:text-slate-400 flex flex-col items-center justify-center gap-3">
      <RefreshCw class="w-8 h-8 animate-spin text-blue-600 dark:text-blue-400" />
      <span class="text-sm font-medium">Memuat daftar tagihan...</span>
    </div>

    <!-- Error State -->
    <div v-else-if="error" class="p-6 bg-rose-50 dark:bg-rose-950/50 border border-rose-200 dark:border-rose-800 rounded-2xl text-rose-700 dark:text-rose-300 text-sm">
      {{ error }}
    </div>

    <!-- Empty State -->
    <div
      v-else-if="filteredInvoices.length === 0"
      class="py-16 text-center bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-8 space-y-3 shadow-sm transition-colors"
    >
      <div class="w-12 h-12 rounded-2xl bg-slate-100 dark:bg-slate-800 flex items-center justify-center mx-auto text-slate-400 dark:text-slate-500">
        <FileText class="w-6 h-6" />
      </div>
      <h3 class="text-sm font-bold text-slate-900 dark:text-white">Tidak Ada Tagihan Ditemukan</h3>
      <p class="text-xs text-slate-500 dark:text-slate-400 max-w-sm mx-auto">
        Tidak ada tagihan yang sesuai dengan filter yang Anda pilih saat ini.
      </p>
    </div>

    <!-- Invoices List / Table -->
    <div v-else class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl overflow-hidden shadow-sm transition-colors">
      <!-- Desktop Table -->
      <div class="hidden md:block overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead>
            <tr class="bg-slate-50/80 dark:bg-[#161E2E] border-b border-slate-200 dark:border-slate-400/[0.12] text-slate-500 dark:text-slate-400 font-semibold uppercase tracking-wider text-[11px]">
              <th class="py-3.5 px-5">No. Invoice</th>
              <th class="py-3.5 px-4">Paket / Layanan</th>
              <th class="py-3.5 px-4">Periode Tagihan</th>
              <th class="py-3.5 px-4">Jatuh Tempo</th>
              <th class="py-3.5 px-4">Total</th>
              <th class="py-3.5 px-4">Status</th>
              <th class="py-3.5 px-5 text-right">Aksi Pembayaran</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 dark:divide-slate-400/[0.08]">
            <tr v-for="inv in paginatedInvoices" :key="inv.id" class="hover:bg-sky-50/40 dark:hover:bg-slate-800/40 transition-colors">
              <td class="py-3.5 px-5 font-mono font-bold text-blue-600 dark:text-blue-400">{{ inv.invoiceNumber }}</td>
              <td class="py-3.5 px-4 font-medium text-slate-800 dark:text-slate-200">{{ inv.profileName }}</td>
              <td class="py-3.5 px-4 text-slate-600 dark:text-slate-400">{{ inv.periodStart }} s/d {{ inv.periodEnd }}</td>
              <td class="py-3.5 px-4 text-slate-500 dark:text-slate-400 font-medium">{{ inv.dueDate }}</td>
              <td class="py-3.5 px-4 font-bold text-slate-900 dark:text-white text-sm">{{ formatRupiah(inv.amount) }}</td>
              <td class="py-3.5 px-4">
                <span
                  class="px-2.5 py-1 rounded text-[10px] font-bold inline-block"
                  :class="{
                    'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800': inv.status === 'PAID',
                    'bg-rose-50 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300 border border-rose-200 dark:border-rose-800': inv.status === 'OVERDUE',
                    'bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border border-amber-200 dark:border-amber-800': inv.status === 'UNPAID',
                    'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700': inv.status === 'CANCELLED',
                  }"
                >
                  {{ inv.status === 'PAID' ? 'LUNAS' : (inv.status === 'OVERDUE' ? 'JATUH TEMPO' : inv.status) }}
                </span>
              </td>
              <td class="py-3.5 px-5 text-right">
                <button
                  v-if="inv.status === 'PAID'"
                  @click="openReceipt(inv)"
                  class="px-3 py-1.5 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-slate-700 rounded-lg text-xs font-semibold transition-colors inline-flex items-center gap-1.5 cursor-pointer"
                >
                  <Receipt class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400" />
                  <span>Kwitansi</span>
                </button>

                <button
                  v-else-if="inv.status === 'UNPAID' || inv.status === 'OVERDUE'"
                  @click="openPay(inv)"
                  class="px-3.5 py-1.5 bg-amber-500 hover:bg-amber-400 text-slate-950 font-bold rounded-lg text-xs transition-colors inline-flex items-center gap-1.5 shadow-sm cursor-pointer"
                >
                  <QrCode class="w-3.5 h-3.5" />
                  <span>Bayar Online</span>
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Mobile Card List -->
      <div class="md:hidden divide-y divide-slate-100 dark:divide-slate-400/[0.08]">
        <div v-for="inv in paginatedInvoices" :key="inv.id" class="p-4 space-y-3">
          <div class="flex items-center justify-between">
            <span class="font-mono font-bold text-blue-600 dark:text-blue-400 text-sm">{{ inv.invoiceNumber }}</span>
            <span
              class="px-2 py-0.5 rounded text-[10px] font-bold"
              :class="{
                'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800': inv.status === 'PAID',
                'bg-rose-50 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300 border border-rose-200 dark:border-rose-800': inv.status === 'OVERDUE',
                'bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border border-amber-200 dark:border-amber-800': inv.status === 'UNPAID',
                'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700': inv.status === 'CANCELLED',
              }"
            >
              {{ inv.status === 'PAID' ? 'LUNAS' : inv.status }}
            </span>
          </div>

          <div class="text-xs space-y-1 text-slate-600 dark:text-slate-400">
            <div class="flex justify-between">
              <span class="text-slate-400 dark:text-slate-500">Paket:</span>
              <span class="font-medium text-slate-800 dark:text-slate-200">{{ inv.profileName }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-slate-400 dark:text-slate-500">Periode:</span>
              <span>{{ inv.periodStart }} s/d {{ inv.periodEnd }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-slate-400 dark:text-slate-500">Jatuh Tempo:</span>
              <span class="text-slate-700 dark:text-slate-300 font-semibold">{{ inv.dueDate }}</span>
            </div>
            <div class="flex justify-between pt-1 border-t border-slate-100 dark:border-slate-400/[0.08] text-sm font-bold">
              <span class="text-slate-800 dark:text-slate-200">Jumlah:</span>
              <span class="text-slate-900 dark:text-white">{{ formatRupiah(inv.amount) }}</span>
            </div>
          </div>

          <div class="pt-2">
            <button
              v-if="inv.status === 'PAID'"
              @click="openReceipt(inv)"
              class="w-full py-2 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-slate-700 rounded-xl text-xs font-semibold transition-colors flex items-center justify-center gap-1.5 cursor-pointer"
            >
              <Receipt class="w-4 h-4 text-blue-600 dark:text-blue-400" />
              <span>Lihat Kwitansi Pembayaran</span>
            </button>

            <button
              v-else-if="inv.status === 'UNPAID' || inv.status === 'OVERDUE'"
              @click="openPay(inv)"
              class="w-full py-2.5 bg-amber-500 hover:bg-amber-400 text-slate-950 font-bold rounded-xl text-xs transition-colors flex items-center justify-center gap-1.5 shadow-sm cursor-pointer"
            >
              <QrCode class="w-4 h-4" />
              <span>Bayar Tagihan Sekarang</span>
            </button>
          </div>
        </div>
      </div>

      <PaginationBar
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total-items="totalItems"
        :total-pages="totalPages"
      />
    </div>

    <!-- Online Payment Modal Component -->
    <OnlinePaymentModal
      :show="showPaymentModal"
      :invoice="selectedInvoice"
      @close="showPaymentModal = false"
      @paid="onPaymentSuccess"
    />

    <!-- Receipt / Kwitansi Modal (Standard A4) -->
    <Teleport to="body">
      <div
        v-if="showReceiptModal && receiptInvoice"
        class="print-modal-root fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 backdrop-blur-sm"
        @click.self="showReceiptModal = false"
      >
        <div class="print-modal-card bg-slate-100 border border-slate-200 rounded-2xl max-w-4xl w-full max-h-[92vh] flex flex-col shadow-2xl overflow-hidden">
          <div class="flex items-center justify-between px-6 py-4 bg-white border-b border-slate-200 print:hidden">
            <div class="flex items-center gap-2">
              <Receipt class="w-5 h-5 text-emerald-600" />
              <h3 class="font-bold text-slate-900 text-base">Invoice &amp; Kwitansi Pembayaran (A4)</h3>
            </div>
            <button
              @click="showReceiptModal = false"
              class="p-1 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition-colors cursor-pointer"
            >
              <X class="w-5 h-5" />
            </button>
          </div>

          <!-- Scrollable A4 Document Preview -->
          <div class="print-modal-scroll p-4 sm:p-6 overflow-y-auto flex-1">
            <InvoiceDocument :invoice="receiptInvoice" />
          </div>

          <div class="flex items-center justify-end gap-3 px-6 py-4 bg-white border-t border-slate-200 print:hidden">
            <button
              @click="printReceipt"
              class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-semibold rounded-xl text-xs transition-colors flex items-center gap-1.5 shadow-sm cursor-pointer"
            >
              <Printer class="w-4 h-4" />
              <span>Cetak / PDF (A4)</span>
            </button>
            <button
              @click="showReceiptModal = false"
              class="px-4 py-2 bg-slate-100 hover:bg-slate-200 text-slate-700 font-medium rounded-xl text-xs transition-colors cursor-pointer"
            >
              Tutup
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>
