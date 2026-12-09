<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import {
  Wifi,
  ShieldAlert,
  ShieldCheck,
  CreditCard,
  QrCode,
  FileText,
  Clock,
  ArrowDownCircle,
  ArrowUpCircle,
  AlertCircle,
  CheckCircle2,
  RefreshCw,
  ExternalLink,
  Receipt,
  Headphones,
  Printer,
  X
} from '@lucide/vue'
import { getCustomerDashboard } from '../../api/customer.js'
import OnlinePaymentModal from '../../components/payment/OnlinePaymentModal.vue'

const router = useRouter()

const loading = ref(true)
const error = ref(null)
const data = ref(null)

// Payment modal state
const showPaymentModal = ref(false)
const selectedInvoice = ref(null)

// Receipt modal state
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

function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  return `${(bytes / Math.pow(1024, i)).toFixed(2)} ${units[i]}`
}

async function loadData() {
  loading.value = true
  error.value = null
  try {
    const res = await getCustomerDashboard()
    data.value = res
  } catch (e) {
    error.value = e.message || 'Gagal memuat data dashboard pelanggan'
  } finally {
    loading.value = false
  }
}

function openPay(inv) {
  selectedInvoice.value = inv
  showPaymentModal.value = true
}

function onPaymentSuccess() {
  loadData()
}

function openReceipt(inv) {
  receiptInvoice.value = inv
  showReceiptModal.value = true
}

function printReceipt() {
  window.print()
}

onMounted(loadData)
</script>

<template>
  <div class="space-y-6">
    <!-- Loading State -->
    <div v-if="loading" class="py-16 text-center text-slate-500 flex flex-col items-center justify-center gap-3">
      <RefreshCw class="w-8 h-8 animate-spin text-blue-600" />
      <span class="text-sm font-medium">Memuat informasi akun & layanan internet Anda...</span>
    </div>

    <!-- Error State -->
    <div v-else-if="error" class="p-6 bg-rose-50 dark:bg-rose-950/50 border border-rose-200 dark:border-rose-800 rounded-2xl text-rose-700 dark:text-rose-300 text-sm space-y-3">
      <div class="flex items-center gap-2 font-bold text-rose-800 dark:text-rose-200">
        <AlertCircle class="w-5 h-5 text-rose-600 dark:text-rose-400" />
        <span>Gagal Memuat Data</span>
      </div>
      <p>{{ error }}</p>
      <button
        @click="loadData"
        class="px-4 py-2 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-semibold transition-colors cursor-pointer"
      >
        Coba Lagi
      </button>
    </div>

    <!-- Main Content when Data is Loaded -->
    <template v-else-if="data">
      <!-- 1. Header Welcome & Service Status Alert -->
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 class="text-xl sm:text-2xl font-bold text-slate-900 dark:text-white tracking-tight">
            Halo, {{ data.customer.fullName || data.customer.username }}
          </h1>
          <p class="text-xs sm:text-sm text-slate-500 dark:text-slate-400 mt-0.5">
            Selamat datang di Portal Layanan Mandiri Pelanggan.
          </p>
        </div>

        <button
          @click="loadData"
          class="inline-flex items-center gap-2 self-start sm:self-auto px-3.5 py-1.5 bg-white dark:bg-[#0F1520] hover:bg-slate-50 dark:hover:bg-slate-800/80 border border-slate-200 dark:border-slate-400/[0.12] text-slate-700 dark:text-slate-200 rounded-xl text-xs font-semibold shadow-sm transition-colors cursor-pointer"
        >
          <RefreshCw class="w-3.5 h-3.5" />
          <span>Segarkan Data</span>
        </button>
      </div>

      <!-- Warning Banner if Service is ISOLATED -->
      <div
        v-if="data.customer.customerStatus === 'Isolated'"
        class="p-5 bg-rose-50/70 dark:bg-rose-950/20 border border-rose-200 dark:border-rose-500/30 rounded-lg space-y-4"
      >
        <div class="flex items-start gap-4">
          <div class="p-3 bg-rose-100 dark:bg-rose-900/50 border border-rose-200 dark:border-rose-800 rounded-xl text-rose-600 dark:text-rose-400 shrink-0">
            <ShieldAlert class="w-7 h-7" />
          </div>
          <div class="space-y-1">
            <h2 class="text-base sm:text-lg font-bold text-rose-950 dark:text-rose-100">
              Layanan Internet Anda Sementara Terisolir
            </h2>
            <p class="text-xs text-rose-800 dark:text-rose-200 leading-relaxed">
              Akses internet dinonaktifkan sementara karena ada tagihan bulanan yang telah melewati tanggal jatuh tempo.
              Setelah pembayaran selesai diverifikasi, koneksi internet Anda akan <strong class="text-rose-950 dark:text-rose-100 font-bold">langsung aktif kembali secara otomatis</strong> tanpa perlu restart router.
            </p>
          </div>
        </div>

        <div v-if="data.unpaidInvoices.length > 0" class="pt-2 flex flex-wrap items-center gap-3">
          <button
            @click="openPay(data.unpaidInvoices[0])"
            class="px-5 py-2.5 bg-amber-500 hover:bg-amber-400 text-slate-950 font-bold rounded-xl text-xs transition-colors flex items-center gap-2 shadow-sm cursor-pointer"
          >
            <QrCode class="w-4 h-4" />
            <span>Bayar Tagihan Sekarang ({{ formatRupiah(data.totalUnpaid) }})</span>
          </button>
        </div>
      </div>

      <!-- Good Standing Banner if Service is ACTIVE -->
      <div
        v-else
        class="p-4 bg-emerald-50/80 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800/80 rounded-2xl flex items-center justify-between gap-3 text-xs shadow-sm"
      >
        <div class="flex items-center gap-3">
          <div class="p-2 bg-emerald-100 dark:bg-emerald-900/60 text-emerald-600 dark:text-emerald-400 rounded-lg">
            <ShieldCheck class="w-5 h-5" />
          </div>
          <div>
            <span class="font-bold text-slate-900 dark:text-emerald-100 block">Status Layanan: Aktif & Lancar</span>
            <span class="text-slate-600 dark:text-emerald-300/80 text-[11px]">Koneksi internet Anda aktif tanpa tunggakan tagihan.</span>
          </div>
        </div>
        <span class="px-2.5 py-1 rounded-full text-[10px] font-bold bg-emerald-100 dark:bg-emerald-900/60 text-emerald-700 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-700">
          TERKONEKSI
        </span>
      </div>

      <!-- 2. Grid Cards Overview -->
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <!-- Card 1: Paket Langganan -->
        <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-5 space-y-3 relative overflow-hidden shadow-sm transition-colors">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">Paket Internet</span>
            <span class="p-2 bg-sky-50 dark:bg-sky-950/60 text-blue-600 dark:text-blue-400 rounded-xl border border-blue-100 dark:border-blue-900">
              <Wifi class="w-4 h-4" />
            </span>
          </div>
          <div>
            <p class="text-lg font-bold text-slate-900 dark:text-white">{{ data.customer.profileName }}</p>
            <p class="text-xs text-blue-600 dark:text-blue-400 font-semibold mt-0.5">Kecepatan: {{ data.customer.rateLimit }}</p>
          </div>
          <div class="pt-2 border-t border-slate-100 dark:border-slate-400/[0.08] flex items-center justify-between text-xs">
            <span class="text-slate-500 dark:text-slate-400">Harga Bulanan:</span>
            <span class="font-bold text-slate-900 dark:text-white">{{ formatRupiah(data.customer.price) }}</span>
          </div>
        </div>

        <!-- Card 2: Status Koneksi & IP -->
        <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-5 space-y-3 shadow-sm transition-colors">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">Status Koneksi</span>
            <span
              class="px-2 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider"
              :class="data.customer.status === 'Online'
                ? 'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800'
                : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700'"
            >
              {{ data.customer.status }}
            </span>
          </div>
          <div>
            <span class="text-xs text-slate-500 dark:text-slate-400 block">IP Address Saat Ini</span>
            <p class="text-base font-mono font-bold text-slate-900 dark:text-white mt-0.5">
              {{ data.customer.ipAddress || '-' }}
            </p>
          </div>
          <div class="pt-2 border-t border-slate-100 dark:border-slate-400/[0.08] flex items-center justify-between text-xs">
            <span class="text-slate-500 dark:text-slate-400">Jatuh Tempo:</span>
            <span class="text-slate-800 dark:text-slate-200 font-semibold">Tgl {{ data.customer.billingDueDay }} setiap bulan</span>
          </div>
        </div>

        <!-- Card 3: Tagihan Menunggu Pembayaran -->
        <div
          class="border rounded-2xl p-5 space-y-3 shadow-sm transition-colors"
          :class="data.unpaidCount > 0 ? 'bg-amber-50/20 dark:bg-amber-950/20 border-amber-300 dark:border-amber-500/60 ring-1 ring-amber-300/40 dark:ring-amber-500/20' : 'bg-white dark:bg-[#0F1520] border-slate-200 dark:border-slate-400/[0.12]'"
        >
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">Tagihan Belum Bayar</span>
            <span
              class="p-2 rounded-xl"
              :class="data.unpaidCount > 0 ? 'bg-amber-50 dark:bg-amber-950/60 text-amber-600 dark:text-amber-400 border border-amber-200 dark:border-amber-800' : 'bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400'"
            >
              <CreditCard class="w-4 h-4" />
            </span>
          </div>
          <div>
            <p class="text-lg font-bold" :class="data.unpaidCount > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-slate-900 dark:text-white'">
              {{ formatRupiah(data.totalUnpaid) }}
            </p>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              {{ data.unpaidCount }} tagihan tertunggak
            </p>
          </div>
          <div class="pt-2 border-t border-slate-100 dark:border-slate-400/[0.08] flex items-center justify-between text-xs">
            <span class="text-slate-500 dark:text-slate-400">Status Bayar:</span>
            <span
              class="font-bold text-[11px]"
              :class="data.unpaidCount > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-emerald-600 dark:text-emerald-400'"
            >
              {{ data.unpaidCount > 0 ? 'Menunggu Pembayaran' : 'Semua Lunas' }}
            </span>
          </div>
        </div>

        <!-- Card 4: Sesi & Pemakaian Data -->
        <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-5 space-y-3 shadow-sm transition-colors">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">Sesi Aktif</span>
            <span class="p-2 bg-purple-50 dark:bg-purple-950/60 text-purple-600 dark:text-purple-400 border border-purple-100 dark:border-purple-900 rounded-xl">
              <Clock class="w-4 h-4" />
            </span>
          </div>

          <div v-if="data.activeSession">
            <p class="text-base font-bold text-slate-900 dark:text-white">{{ data.activeSession.uptimeFormatted }}</p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">Mulai: {{ data.activeSession.startTime }}</p>
          </div>
          <div v-else>
            <p class="text-sm font-semibold text-slate-500 dark:text-slate-400">Tidak ada sesi aktif</p>
            <p class="text-[11px] text-slate-400 dark:text-slate-500 mt-0.5">Router sedang offline</p>
          </div>

          <div v-if="data.activeSession" class="pt-2 border-t border-slate-100 dark:border-slate-400/[0.08] grid grid-cols-2 gap-2 text-[11px]">
            <div class="flex items-center gap-1 text-slate-600 dark:text-slate-300 font-medium">
              <ArrowDownCircle class="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
              <span>{{ formatBytes(data.activeSession.downloadBytes) }}</span>
            </div>
            <div class="flex items-center gap-1 text-slate-600 dark:text-slate-300 font-medium text-right justify-end">
              <ArrowUpCircle class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400" />
              <span>{{ formatBytes(data.activeSession.uploadBytes) }}</span>
            </div>
          </div>
          <div v-else class="pt-2 border-t border-slate-100 dark:border-slate-400/[0.08] text-[11px] text-slate-400 dark:text-slate-500">
            Akan tercatat saat router terhubung
          </div>
        </div>
      </div>

      <!-- 3. Unpaid Invoices Section (if any) -->
      <div v-if="data.unpaidInvoices && data.unpaidInvoices.length > 0" class="bg-white dark:bg-[#0F1520] border border-amber-300 dark:border-amber-500/50 rounded-2xl p-5 sm:p-6 space-y-4 shadow-sm transition-colors">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2.5">
            <div class="p-2 bg-amber-50 dark:bg-amber-950/60 text-amber-600 dark:text-amber-400 border border-amber-200 dark:border-amber-800 rounded-xl">
              <CreditCard class="w-5 h-5" />
            </div>
            <div>
              <h2 class="text-sm sm:text-base font-bold text-slate-900 dark:text-white">
                Tagihan Menunggu Pembayaran
              </h2>
              <p class="text-xs text-slate-500 dark:text-slate-400">
                Lakukan pembayaran mandiri untuk memastikan layanan internet Anda tetap aktif lancar.
              </p>
            </div>
          </div>
          <span class="px-2.5 py-1 rounded-full text-xs font-bold bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border border-amber-200 dark:border-amber-800">
            {{ data.unpaidInvoices.length }} Tagihan
          </span>
        </div>

        <div class="divide-y divide-slate-100 dark:divide-slate-400/[0.08]">
          <div
            v-for="inv in data.unpaidInvoices"
            :key="inv.id"
            class="py-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4"
          >
            <div class="space-y-1">
              <div class="flex items-center gap-2">
                <span class="font-mono text-sm font-bold text-blue-600 dark:text-blue-400">{{ inv.invoiceNumber }}</span>
                <span
                  class="px-2 py-0.5 rounded text-[10px] font-bold"
                  :class="inv.status === 'OVERDUE'
                    ? 'bg-rose-50 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300 border border-rose-200 dark:border-rose-800'
                    : 'bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border border-amber-200 dark:border-amber-800'"
                >
                  {{ inv.status === 'OVERDUE' ? 'JATUH TEMPO' : 'BELUM DIBAYAR' }}
                </span>
              </div>
              <p class="text-xs text-slate-500 dark:text-slate-400">
                Periode: {{ inv.periodStart }} s/d {{ inv.periodEnd }} &bull; Jatuh Tempo: <strong class="text-slate-800 dark:text-slate-200">{{ inv.dueDate }}</strong>
              </p>
            </div>

            <div class="flex items-center gap-4 self-end sm:self-auto">
              <div class="text-right">
                <span class="text-xs text-slate-500 dark:text-slate-400 block">Total Tagihan</span>
                <span class="text-base font-extrabold text-slate-900 dark:text-white">{{ formatRupiah(inv.amount) }}</span>
              </div>

              <button
                @click="openPay(inv)"
                class="px-3.5 py-2 bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] font-medium rounded-md text-xs transition-colors flex items-center gap-1.5 cursor-pointer"
              >
                <QrCode class="w-4 h-4" />
                <span>Bayar Online</span>
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- 4. Recent Invoices History Section -->
      <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-5 sm:p-6 space-y-4 shadow-sm transition-colors">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2">
            <FileText class="w-4 h-4 text-blue-600 dark:text-blue-400" />
            <h2 class="text-sm sm:text-base font-bold text-slate-900 dark:text-white">
              Riwayat Tagihan Terakhir
            </h2>
          </div>

          <router-link
            to="/invoices"
            class="text-xs font-bold text-blue-600 dark:text-blue-400 hover:text-blue-700 dark:hover:text-blue-300 flex items-center gap-1 transition-colors"
          >
            <span>Lihat Semua</span>
            <ExternalLink class="w-3.5 h-3.5" />
          </router-link>
        </div>

        <div v-if="!data.recentInvoices || data.recentInvoices.length === 0" class="py-8 text-center text-xs text-slate-400 dark:text-slate-500">
          Belum ada riwayat tagihan yang tercatat.
        </div>

        <div v-else class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead>
              <tr class="border-b border-slate-200 dark:border-slate-400/[0.12] text-slate-500 dark:text-slate-400 font-semibold uppercase tracking-wider text-[10px] bg-slate-50/70 dark:bg-[#161E2E]">
                <th class="py-2.5 px-3">No. Invoice</th>
                <th class="py-2.5 px-3">Periode</th>
                <th class="py-2.5 px-3">Jatuh Tempo</th>
                <th class="py-2.5 px-3">Jumlah</th>
                <th class="py-2.5 px-3">Status</th>
                <th class="py-2.5 px-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-slate-400/[0.08]">
              <tr v-for="inv in data.recentInvoices" :key="inv.id" class="hover:bg-sky-50/40 dark:hover:bg-slate-800/40 transition-colors">
                <td class="py-3 px-3 font-mono font-bold text-blue-600 dark:text-blue-400">{{ inv.invoiceNumber }}</td>
                <td class="py-3 px-3 text-slate-700 dark:text-slate-300">{{ inv.periodStart }} s/d {{ inv.periodEnd }}</td>
                <td class="py-3 px-3 text-slate-500 dark:text-slate-400">{{ inv.dueDate }}</td>
                <td class="py-3 px-3 font-bold text-slate-900 dark:text-white">{{ formatRupiah(inv.amount) }}</td>
                <td class="py-3 px-3">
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
                </td>
                <td class="py-3 px-3 text-right">
                  <button
                    v-if="inv.status === 'PAID'"
                    @click="openReceipt(inv)"
                    class="px-2.5 py-1 bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-slate-700 rounded-lg text-xs font-semibold transition-colors inline-flex items-center gap-1 cursor-pointer"
                  >
                    <Receipt class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400" />
                    <span>Kwitansi</span>
                  </button>

                  <button
                    v-else-if="inv.status === 'UNPAID' || inv.status === 'OVERDUE'"
                    @click="openPay(inv)"
                    class="px-2.5 py-1 bg-amber-500 hover:bg-amber-400 text-slate-950 rounded-lg text-xs font-bold transition-colors inline-flex items-center gap-1 shadow-sm cursor-pointer"
                  >
                    <QrCode class="w-3.5 h-3.5" />
                    <span>Bayar</span>
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- 5. Quick Support Contact Banner -->
      <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-5 flex flex-col sm:flex-row items-center justify-between gap-4 shadow-sm transition-colors">
        <div class="flex items-center gap-3">
          <div class="p-2.5 bg-emerald-50 dark:bg-emerald-950/60 text-emerald-600 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800 rounded-xl">
            <Headphones class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Butuh Bantuan Kendala Internet?</h3>
            <p class="text-xs text-slate-500 dark:text-slate-400">Tim Customer Support kami siap membantu kendala teknis dan administrasi Anda.</p>
          </div>
        </div>

        <a
          :href="`https://wa.me/${data.tenantInfo?.supportPhone || '6281234567890'}?text=Halo%2C+saya+pelanggan+CID%3A+${data.customer.username}+butuh+bantuan+terkait+layanan+internet.`"
          target="_blank"
          class="px-4 py-2 bg-emerald-600 hover:bg-emerald-500 text-white font-bold rounded-xl text-xs transition-colors flex items-center gap-1.5 shadow-sm shrink-0"
        >
          <Headphones class="w-4 h-4" />
          <span>Chat WhatsApp CS</span>
        </a>
      </div>
    </template>

    <!-- Online Payment Modal Component -->
    <OnlinePaymentModal
      :show="showPaymentModal"
      :invoice="selectedInvoice"
      @close="showPaymentModal = false"
      @paid="onPaymentSuccess"
    />

    <!-- Receipt / Kwitansi Modal -->
    <div
      v-if="showReceiptModal && receiptInvoice"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 backdrop-blur-sm"
      @click.self="showReceiptModal = false"
    >
      <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl max-w-lg w-full p-6 space-y-6 shadow-2xl relative transition-colors">
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-400/[0.12] pb-4">
          <div class="flex items-center gap-2">
            <Receipt class="w-5 h-5 text-emerald-600 dark:text-emerald-400" />
            <h3 class="font-bold text-slate-900 dark:text-white text-base">Kwitansi Pembayaran Resmi</h3>
          </div>
          <button
            @click="showReceiptModal = false"
            class="p-1 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
          >
            <X class="w-5 h-5" />
          </button>
        </div>

        <!-- Receipt Content Printable Area -->
        <div id="receipt-print-area" class="space-y-4 text-xs">
          <div class="text-center pb-3 border-b border-slate-200 dark:border-slate-400/[0.12]">
            <span class="text-lg font-black text-slate-900 dark:text-white tracking-wider">ONEBIT NETWORK</span>
            <p class="text-slate-500 dark:text-slate-400 text-[11px] mt-0.5">Bukti Transaksi Pembayaran Layanan Internet</p>
          </div>

          <div class="space-y-2 text-slate-700 dark:text-slate-200">
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">No. Invoice:</span>
              <span class="font-mono font-bold text-slate-900 dark:text-white">{{ receiptInvoice.invoiceNumber }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">Nama Pelanggan:</span>
              <span class="font-semibold text-slate-900 dark:text-white">{{ receiptInvoice.customerName }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">ID Pelanggan (CID):</span>
              <span class="font-mono font-bold text-blue-600 dark:text-blue-400">{{ receiptInvoice.username }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">Paket Langganan:</span>
              <span class="text-slate-900 dark:text-white font-medium">{{ receiptInvoice.profileName }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">Periode Layanan:</span>
              <span class="text-slate-900 dark:text-white font-medium">{{ receiptInvoice.periodStart }} s/d {{ receiptInvoice.periodEnd }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">Waktu Pembayaran:</span>
              <span class="text-emerald-600 dark:text-emerald-400 font-bold">{{ receiptInvoice.paidAt || '-' }}</span>
            </div>
            <div class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">Metode Pembayaran:</span>
              <span class="text-slate-900 dark:text-white uppercase font-semibold">{{ receiptInvoice.paymentMethod || 'Online Gateway' }}</span>
            </div>
            <div v-if="receiptInvoice.paymentReference" class="flex justify-between py-1">
              <span class="text-slate-500 dark:text-slate-400">No. Referensi:</span>
              <span class="font-mono text-[11px] text-slate-700 dark:text-slate-300">{{ receiptInvoice.paymentReference }}</span>
            </div>

            <div class="pt-3 border-t border-slate-200 dark:border-slate-400/[0.12] flex justify-between items-center text-sm font-bold">
              <span class="text-slate-900 dark:text-white">Total Lunas:</span>
              <span class="text-emerald-600 dark:text-emerald-400 text-base">{{ formatRupiah(receiptInvoice.amount) }}</span>
            </div>

            <div class="pt-2 text-center text-[10px] text-slate-500 dark:text-slate-400">
              Status: <span class="text-emerald-600 dark:text-emerald-400 font-bold">LUNAS / BERHASIL</span>. Terima kasih atas pembayaran Anda.
            </div>
          </div>
        </div>

        <div class="flex items-center justify-end gap-3 pt-3 border-t border-slate-200 dark:border-slate-400/[0.12]">
          <button
            @click="printReceipt"
            class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-semibold rounded-xl text-xs transition-colors flex items-center gap-1.5 shadow-sm cursor-pointer"
          >
            <Printer class="w-4 h-4" />
            <span>Cetak Kwitansi</span>
          </button>
          <button
            @click="showReceiptModal = false"
            class="px-4 py-2 bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 font-medium rounded-xl text-xs transition-colors cursor-pointer"
          >
            Tutup
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
