<script setup>
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import {
  ShieldAlert,
  AlertCircle,
  CreditCard,
  PhoneCall,
  CheckCircle,
  RefreshCw,
  FileText,
  Building2,
  QrCode
} from '@lucide/vue'
import { getPublicIsolatedInfo } from '../../api/invoices.js'
import OnlinePaymentModal from '../../components/payment/OnlinePaymentModal.vue'

const route = useRoute()

const loading = ref(true)
const error = ref(null)
const data = ref(null)
const showOnlinePayModal = ref(false)
const selectedInvoice = ref(null)
const manualCid = ref('')

function openPayOnline(inv) {
  selectedInvoice.value = inv
  showOnlinePayModal.value = true
}

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

async function fetchInfo() {
  loading.value = true
  error.value = null
  const cid = route.query.cid || manualCid.value || ''
  const ip = route.query.ip || ''

  try {
    const res = await getPublicIsolatedInfo({ cid, ip })
    data.value = res
  } catch (e) {
    error.value = e.message || 'Data tagihan tidak ditemukan. Hubungi layanan pelanggan.'
  } finally {
    loading.value = false
  }
}

onMounted(fetchInfo)
</script>

<template>
  <div class="min-h-screen bg-[#F0F8FD] text-slate-800 flex flex-col items-center justify-center p-4 sm:p-6 font-sans">
    <div class="max-w-2xl w-full space-y-6">
      <!-- Header Banner -->
      <div class="bg-white border border-rose-200 rounded-2xl p-6 sm:p-8 text-center relative overflow-hidden shadow-xl">
        <div class="absolute -top-10 -right-10 w-40 h-40 bg-rose-500/5 rounded-full blur-3xl pointer-events-none"></div>
        <div class="absolute -bottom-10 -left-10 w-40 h-40 bg-blue-500/5 rounded-full blur-3xl pointer-events-none"></div>

        <div class="inline-flex items-center justify-center p-3.5 bg-rose-50 border border-rose-200 rounded-2xl text-rose-600 mb-4 animate-bounce">
          <ShieldAlert class="w-10 h-10" />
        </div>

        <h1 class="text-2xl sm:text-3xl font-extrabold text-slate-900 tracking-tight">
          Layanan Internet Sementara Terisolir
        </h1>
        <p class="text-slate-600 text-sm mt-2 max-w-md mx-auto">
          Akses internet Anda saat ini dinonaktifkan sementara karena adanya tagihan langganan yang telah melewati batas jatuh tempo.
        </p>

        <!-- Status Card -->
        <div v-if="loading" class="mt-6 p-4 bg-slate-50 rounded-xl border border-slate-200 text-slate-500 text-sm flex items-center justify-center gap-2">
          <RefreshCw class="w-4 h-4 animate-spin text-blue-600" />
          Memeriksa data pelanggan...
        </div>

        <div v-else-if="error" class="mt-6 p-5 bg-rose-50 rounded-xl border border-rose-200 text-rose-700 text-sm space-y-3">
          <p class="font-medium">{{ error }}</p>
          <div class="flex items-center gap-2 max-w-sm mx-auto pt-2">
            <input
              v-model="manualCid"
              type="text"
              placeholder="Masukkan ID Pelanggan (CID)"
              class="w-full bg-white border border-rose-300 rounded-lg px-3 py-2 text-xs text-slate-800 outline-none focus:border-blue-500 shadow-sm"
              @keyup.enter="fetchInfo"
            />
            <button
              @click="fetchInfo"
              class="px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white font-bold text-xs rounded-lg whitespace-nowrap shadow-sm transition-colors"
            >
              Cari
            </button>
          </div>
        </div>

        <div v-else-if="data" class="mt-6 bg-slate-50 border border-slate-200 rounded-xl p-4 sm:p-5 text-left text-xs space-y-3">
          <div class="grid grid-cols-2 gap-2 border-b border-slate-200 pb-3">
            <div>
              <span class="text-slate-500 block">Nama Pelanggan</span>
              <span class="text-slate-900 font-bold text-sm">{{ data.fullName }}</span>
            </div>
            <div class="text-right">
              <span class="text-slate-500 block">ID Pelanggan (CID)</span>
              <span class="text-blue-600 font-mono font-bold text-sm">{{ data.username }}</span>
            </div>
          </div>

          <div class="flex justify-between items-center py-1">
            <span class="text-slate-500">Paket Langganan:</span>
            <span class="text-slate-800 font-medium">{{ data.profileName || 'Internet Regular' }}</span>
          </div>

          <div class="flex justify-between items-center py-1">
            <span class="text-slate-500">Status Akun:</span>
            <span class="px-2 py-0.5 rounded text-[11px] font-bold bg-rose-50 text-rose-700 border border-rose-200">
              {{ data.customerStatus }}
            </span>
          </div>

          <div class="flex justify-between items-center pt-2 border-t border-slate-200 text-sm font-bold">
            <span class="text-slate-700">Total Tunggakan:</span>
            <span class="text-rose-600 text-base">{{ formatRupiah(data.totalUnpaid) }}</span>
          </div>
        </div>
      </div>

      <!-- Unpaid Invoices List -->
      <div v-if="data && data.invoices && data.invoices.length > 0" class="bg-white border border-slate-200 rounded-2xl p-5 sm:p-6 space-y-4 shadow-sm">
        <h2 class="text-sm font-bold text-slate-900 uppercase tracking-wider flex items-center gap-2">
          <FileText class="w-4 h-4 text-blue-600" />
          Rincian Tagihan Tertunggak
        </h2>

        <div class="divide-y divide-slate-100 text-xs">
          <div v-for="inv in data.invoices" :key="inv.id" class="py-3 flex items-center justify-between gap-2">
            <div>
              <p class="font-mono text-blue-600 font-bold">{{ inv.invoiceNumber }}</p>
              <p class="text-slate-500 mt-0.5">Jatuh Tempo: {{ inv.dueDate }}</p>
            </div>
            <div class="flex items-center gap-3">
              <div class="text-right">
                <p class="font-bold text-slate-900 text-sm">{{ formatRupiah(inv.amount) }}</p>
                <span class="text-[10px] px-1.5 py-0.5 rounded font-bold bg-rose-50 text-rose-700 border border-rose-200">
                  {{ inv.status }}
                </span>
              </div>
              <button
                @click="openPayOnline(inv)"
                class="px-3 py-1.5 bg-amber-500 hover:bg-amber-400 text-slate-900 font-bold rounded-lg text-xs transition-colors flex items-center gap-1 shadow-sm shrink-0"
              >
                <QrCode class="w-3.5 h-3.5" />
                <span>Bayar Online</span>
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Online Payment Modal Component -->
      <OnlinePaymentModal
        :show="showOnlinePayModal"
        :invoice="selectedInvoice"
        @close="showOnlinePayModal = false"
        @paid="fetchInfo"
      />

      <!-- Payment Guide & Channels -->
      <div class="bg-white border border-slate-200 rounded-2xl p-5 sm:p-6 space-y-4 shadow-sm">
        <h2 class="text-sm font-bold text-slate-900 uppercase tracking-wider flex items-center gap-2">
          <CreditCard class="w-4 h-4 text-emerald-600" />
          Cara & Rekening Pembayaran
        </h2>

        <p class="text-xs text-slate-600 leading-relaxed">
          Silakan melakukan transfer tagihan ke salah satu rekening resmi di bawah ini, atau gunakan QRIS untuk proses instan:
        </p>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
          <div class="p-3.5 bg-slate-50 rounded-xl border border-slate-200 space-y-1">
            <div class="flex items-center gap-2 text-slate-900 font-bold">
              <Building2 class="w-4 h-4 text-blue-600" />
              Bank BCA
            </div>
            <p class="font-mono text-sm font-bold text-blue-700">8820 1928 3391</p>
            <p class="text-slate-500 text-[11px]">a/n ONEBIT NETWORK</p>
          </div>

          <div class="p-3.5 bg-slate-50 rounded-xl border border-slate-200 space-y-1">
            <div class="flex items-center gap-2 text-slate-900 font-bold">
              <Building2 class="w-4 h-4 text-blue-600" />
              Bank BRI
            </div>
            <p class="font-mono text-sm font-bold text-blue-700">0123 0100 9928 531</p>
            <p class="text-slate-500 text-[11px]">a/n ONEBIT NETWORK</p>
          </div>
        </div>

        <div class="p-4 bg-emerald-50 border border-emerald-200 rounded-xl text-xs text-emerald-800 flex items-start gap-3">
          <CheckCircle class="w-5 h-5 shrink-0 text-emerald-600 mt-0.5" />
          <div>
            <strong class="text-slate-900 block mb-0.5">Aktivasi Otomatis:</strong>
            Setelah transfer berhasil diverifikasi oleh kasir/sistem, koneksi internet Anda akan aktif kembali secara otomatis dalam hitungan detik tanpa perlu restart router.
          </div>
        </div>

        <div class="flex flex-col sm:flex-row gap-3 pt-2">
          <a
            :href="`https://wa.me/6281234567890?text=${encodeURIComponent(
              'Halo Admin, saya ingin konfirmasi pembayaran tagihan internet untuk CID: ' + (data?.username || '') + ' - Total: ' + formatRupiah(data?.totalUnpaid || 0)
            )}`"
            target="_blank"
            class="flex-1 py-3 px-4 bg-emerald-600 hover:bg-emerald-500 text-white font-bold text-xs rounded-xl flex items-center justify-center gap-2 transition-colors shadow-sm"
          >
            <PhoneCall class="w-4 h-4" />
            Konfirmasi ke WhatsApp Admin
          </a>

          <button
            @click="fetchInfo"
            class="py-3 px-4 bg-slate-100 hover:bg-slate-200 text-slate-700 font-semibold text-xs rounded-xl flex items-center justify-center gap-2 border border-slate-200 transition-colors"
          >
            <RefreshCw class="w-4 h-4" />
            Cek Status Pembayaran
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
