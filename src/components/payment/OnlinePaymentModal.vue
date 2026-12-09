<script setup>
import { ref, watch, onUnmounted } from 'vue'
import {
  CreditCard,
  QrCode,
  CheckCircle,
  Copy,
  Check,
  ExternalLink,
  RefreshCw,
  X,
  AlertCircle,
  Clock,
  Zap,
  Building
} from '@lucide/vue'
import { getPublicPaymentChannels, createPublicPayment, checkInvoiceStatus } from '../../api/paymentGateways.js'

const props = defineProps({
  show: { type: Boolean, default: false },
  invoice: { type: Object, default: null }
})

const emit = defineEmits(['close', 'paid'])

const loadingChannels = ref(true)
const creatingPayment = ref(false)
const error = ref(null)

const channels = ref([])
const provider = ref('')
const selectedChannel = ref('')

const paymentResult = ref(null)
const isPaid = ref(false)
const copied = ref(false)

let pollTimer = null

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

async function loadChannels() {
  if (!props.invoice?.id) return
  loadingChannels.value = true
  error.value = null
  paymentResult.value = null
  isPaid.value = false
  try {
    const res = await getPublicPaymentChannels(props.invoice.id)
    if (res.status === 'PAID') {
      isPaid.value = true
      return
    }
    channels.value = res.channels || []
    provider.value = res.provider || ''
    if (channels.value.length > 0) {
      selectedChannel.value = channels.value[0].code
    }

    // Auto-redirect if provider is Xendit or unified checkout
    if (provider.value === 'xendit' || (channels.value.length === 1 && channels.value[0]?.code === 'xendit_checkout')) {
      await handleGeneratePayment()
    }
  } catch (e) {
    error.value = e.message || 'Gagal memuat metode pembayaran online'
  } finally {
    loadingChannels.value = false
  }
}

async function handleGeneratePayment() {
  creatingPayment.value = true
  error.value = null
  try {
    const redirectUrl = window.location.href
    const res = await createPublicPayment(props.invoice.id, selectedChannel.value || '', redirectUrl)
    paymentResult.value = res
    startPolling()

    if (res.checkoutUrl) {
      // Langsung redirect ke halaman resmi pembayaran Xendit
      window.location.href = res.checkoutUrl
    }
  } catch (e) {
    error.value = e.message || 'Gagal membuat transaksi pembayaran'
  } finally {
    creatingPayment.value = false
  }
}

function startPolling() {
  stopPolling()
  pollTimer = setInterval(async () => {
    if (!props.invoice?.id) return
    try {
      const res = await checkInvoiceStatus(props.invoice.id)
      if (res.isPaid) {
        isPaid.value = true
        stopPolling()
        emit('paid', props.invoice)
      }
    } catch {
      // ignore transient polling error
    }
  }, 3500)
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function copyCode(text) {
  if (!text) return
  navigator.clipboard.writeText(text)
  copied.value = true
  setTimeout(() => (copied.value = false), 2500)
}

function getQrImageSrc(res) {
  if (res.qrImageUrl) return res.qrImageUrl
  if (res.payCode && res.payCode.startsWith('000201')) {
    // Generate QR image from raw QR string using quickchart QR API
    return `https://quickchart.io/qr?text=${encodeURIComponent(res.payCode)}&size=240`
  }
  return ''
}

watch(
  () => props.show,
  (val) => {
    if (val && props.invoice) {
      loadChannels()
    } else {
      stopPolling()
    }
  }
)

onUnmounted(stopPolling)
</script>

<template>
  <div
    v-if="show"
    class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 backdrop-blur-sm"
  >
    <div class="bg-white dark:bg-[#111C44] border border-slate-200 dark:border-[#24346E] rounded-2xl max-w-lg w-full p-6 shadow-2xl space-y-4 max-h-[90vh] overflow-y-auto text-slate-800 dark:text-slate-100 transition-colors">
      <!-- Modal Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-[#24346E] pb-3">
        <div class="flex items-center gap-2.5">
          <CreditCard class="w-5 h-5 text-blue-600 dark:text-blue-400" />
          <div>
            <h3 class="text-base font-bold text-slate-900 dark:text-white tracking-tight">Pembayaran Online</h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 font-mono">#{{ invoice?.invoiceNumber }}</p>
          </div>
        </div>
        <button @click="emit('close')" class="text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer">
          <X class="w-5 h-5" />
        </button>
      </div>

      <!-- State: Already Paid / Success -->
      <div v-if="isPaid" class="text-center py-6 space-y-3">
        <div class="w-16 h-16 bg-emerald-50 dark:bg-emerald-950/60 border border-emerald-200 dark:border-emerald-800 text-emerald-600 dark:text-emerald-400 rounded-full flex items-center justify-center mx-auto animate-bounce">
          <CheckCircle class="w-8 h-8" />
        </div>
        <h4 class="text-lg font-bold text-slate-900 dark:text-white">Pembayaran Berhasil Diterima!</h4>
        <p class="text-xs text-slate-600 dark:text-slate-300 max-w-xs mx-auto">
          Tagihan Anda telah lunas. Layanan internet Anda telah otomatis diaktifkan kembali.
        </p>
        <div class="pt-2">
          <button
            @click="emit('close')"
            class="px-6 py-2 bg-emerald-600 hover:bg-emerald-500 text-white font-bold text-xs rounded-lg transition-colors cursor-pointer"
          >
            Selesai
          </button>
        </div>
      </div>

      <!-- State: Error Loading -->
      <div v-else-if="error && !paymentResult" class="p-4 bg-rose-50 dark:bg-rose-950/60 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 rounded-xl text-xs space-y-2">
        <div class="flex items-center gap-2">
          <AlertCircle class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400" />
          <span>{{ error }}</span>
        </div>
      </div>

      <!-- State: Loading Channels or Creating Payment -->
      <div v-else-if="loadingChannels || creatingPayment" class="text-center py-8 text-slate-500 dark:text-slate-400 text-xs space-y-3">
        <RefreshCw class="w-7 h-7 animate-spin mx-auto text-blue-600 dark:text-blue-400" />
        <div class="space-y-1">
          <p class="font-bold text-slate-900 dark:text-white text-sm">Menghubungkan ke Sistem Pembayaran Online...</p>
          <p class="text-slate-500 dark:text-slate-400 text-xs">Mengarahkan Anda langsung ke halaman pembayaran resmi...</p>
        </div>
      </div>

      <!-- State: Step 2 - Display Checkout / QRIS / VA Payment Result -->
      <div v-else-if="paymentResult" class="space-y-4">
        <!-- Amount Breakdown -->
        <div class="bg-slate-50 dark:bg-[#0D1636] border border-slate-200 dark:border-[#24346E] rounded-xl p-4 flex items-center justify-between">
          <div>
            <span class="text-xs text-slate-500 dark:text-slate-400 block font-medium">Total yang Harus Dibayar:</span>
            <span class="text-xl font-bold text-blue-600 dark:text-blue-400 font-mono">
              {{ formatRupiah(paymentResult.totalAmount) }}
            </span>
          </div>
          <span class="px-2.5 py-1 rounded text-xs font-semibold uppercase bg-sky-50 dark:bg-sky-950/60 border border-blue-200 dark:border-blue-800 text-blue-700 dark:text-blue-300">
            {{ paymentResult.provider || 'ONLINE' }}
          </span>
        </div>

        <!-- Hosted Checkout Page (Xendit) -->
        <div
          v-if="paymentResult.checkoutUrl"
          class="bg-slate-50 dark:bg-[#0D1636] border border-slate-200 dark:border-[#24346E] rounded-2xl p-6 text-center space-y-4"
        >
          <div class="w-14 h-14 bg-sky-100 dark:bg-sky-950/80 border border-blue-200 dark:border-blue-800 text-blue-600 dark:text-blue-400 rounded-2xl flex items-center justify-center mx-auto shadow-sm">
            <ExternalLink class="w-7 h-7 animate-pulse" />
          </div>

          <div class="space-y-1">
            <h4 class="text-sm font-bold text-slate-900 dark:text-white">Mengalihkan ke Halaman Pembayaran...</h4>
            <p class="text-xs text-slate-500 dark:text-slate-400 max-w-sm mx-auto leading-relaxed">
              Pilih metode pembayaran (QRIS, Virtual Account BCA/BNI/BRI/Mandiri, E-Wallet, atau Indomaret) langsung di halaman resmi Xendit.
            </p>
          </div>

          <div class="flex flex-col sm:flex-row items-center justify-center gap-2.5 pt-1">
            <a
              :href="paymentResult.checkoutUrl"
              class="w-full sm:w-auto inline-flex items-center justify-center gap-2 px-6 py-2.5 rounded-xl bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold transition-all shadow-md shadow-blue-600/25"
            >
              <span>Buka Halaman Pembayaran</span>
              <ExternalLink class="w-4 h-4" />
            </a>

            <button
              @click="copyCode(paymentResult.checkoutUrl)"
              type="button"
              class="w-full sm:w-auto inline-flex items-center justify-center gap-1.5 px-4 py-2.5 bg-white dark:bg-[#111C44] hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-[#24346E] rounded-xl text-xs font-medium transition-colors cursor-pointer"
            >
              <component :is="copied ? Check : Copy" class="w-4 h-4" :class="copied ? 'text-emerald-600 dark:text-emerald-400' : ''" />
              <span>{{ copied ? 'Tautan Disalin!' : 'Salin Link Pembayaran' }}</span>
            </button>
          </div>
        </div>

        <!-- QRIS Display -->
        <div
          v-else-if="paymentResult.qrImageUrl || (paymentResult.payCode && paymentResult.payCode.startsWith('000201'))"
          class="bg-white dark:bg-[#0D1636] rounded-xl p-5 text-center space-y-3 text-slate-900 dark:text-white border border-slate-200 dark:border-[#24346E] shadow-sm"
        >
          <div class="border-b border-slate-200 dark:border-[#24346E] pb-2">
            <span class="font-bold text-xs tracking-wider text-slate-950 dark:text-white uppercase block">QRIS PEMBAYARAN</span>
            <span class="text-[10px] text-slate-500 dark:text-slate-400 block">Scan dengan GoPay, BCA, ShopeePay, Dana, OVO, LinkAja, dll.</span>
          </div>

          <div class="flex justify-center my-2">
            <div class="qr-code-bg p-2 rounded-xl bg-white shadow-sm inline-block border border-slate-200 dark:border-slate-300">
              <img
                :src="getQrImageSrc(paymentResult)"
                alt="QR Code Pembayaran"
                class="w-48 h-48 block"
              />
            </div>
          </div>

          <p class="text-[10px] text-slate-500 dark:text-slate-400 font-mono">
            Kode QRIS berlaku hingga: {{ paymentResult.expiresAt }}
          </p>
        </div>

        <!-- Virtual Account Box -->
        <div
          v-else-if="paymentResult.payCode && !paymentResult.payCode.startsWith('http')"
          class="bg-slate-50 dark:bg-[#0D1636] border border-slate-200 dark:border-[#24346E] rounded-xl p-5 text-center space-y-3"
        >
          <span class="text-xs text-slate-500 dark:text-slate-400 block uppercase font-medium">Nomor Virtual Account</span>
          <div class="flex items-center justify-center gap-2">
            <span class="font-mono text-xl font-bold text-blue-700 dark:text-blue-400 tracking-wider bg-white dark:bg-[#111C44] px-3 py-1.5 rounded-lg border border-slate-300 dark:border-[#24346E] select-all">
              {{ paymentResult.payCode }}
            </span>
            <button
              @click="copyCode(paymentResult.payCode)"
              class="p-2 bg-white dark:bg-[#111C44] hover:bg-slate-100 dark:hover:bg-slate-800 rounded-lg text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-[#24346E] transition-colors cursor-pointer"
              title="Salin Nomor VA"
            >
              <component :is="copied ? Check : Copy" class="w-4 h-4" :class="copied ? 'text-emerald-600 dark:text-emerald-400' : ''" />
            </button>
          </div>
          <span v-if="copied" class="text-[11px] text-emerald-600 dark:text-emerald-400 font-medium block">Nomor VA berhasil disalin!</span>
        </div>

        <!-- Live Auto-Polling Status Badge -->
        <div class="bg-slate-50 dark:bg-[#0D1636] border border-slate-200 dark:border-[#24346E] rounded-lg p-3 text-center text-xs text-slate-600 dark:text-slate-300 flex items-center justify-center gap-2">
          <RefreshCw class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400 animate-spin" />
          <span>Menunggu konfirmasi pembayaran otomatis...</span>
        </div>
      </div>

      <!-- State: Step 1 - Select Payment Channel -->
      <div v-else class="space-y-4 text-sm">
        <!-- Invoice Summary -->
        <div class="bg-slate-50 dark:bg-[#0D1636] border border-slate-200 dark:border-[#24346E] rounded-xl p-3.5 flex justify-between items-center text-xs">
          <div>
            <span class="text-slate-500 dark:text-slate-400 block font-medium">Paket Internet:</span>
            <span class="font-bold text-slate-900 dark:text-white">{{ invoice?.profileName }}</span>
          </div>
          <div class="text-right">
            <span class="text-slate-500 dark:text-slate-400 block font-medium">Total Tagihan:</span>
            <span class="font-bold text-base text-blue-600 dark:text-blue-400 font-mono">{{ formatRupiah(invoice?.amount) }}</span>
          </div>
        </div>

        <!-- Channel List -->
        <div class="space-y-2">
          <label class="block text-xs font-semibold text-slate-700 dark:text-slate-300">Pilih Metode Pembayaran Online:</label>
          <div class="space-y-2 max-h-52 overflow-y-auto pr-1">
            <label
              v-for="ch in channels"
              :key="ch.code"
              class="flex items-center justify-between p-3 rounded-xl border cursor-pointer transition-all"
              :class="selectedChannel === ch.code ? 'bg-sky-50 dark:bg-sky-950/60 border-blue-500 dark:border-blue-400 ring-1 ring-blue-500 dark:ring-blue-400' : 'bg-white dark:bg-[#0D1636] border-slate-200 dark:border-[#24346E] hover:bg-slate-50 dark:hover:bg-slate-800/60'"
            >
              <div class="flex items-center gap-3">
                <input
                  type="radio"
                  name="payment_channel"
                  :value="ch.code"
                  v-model="selectedChannel"
                  class="text-blue-600 focus:ring-blue-500"
                />
                <div>
                  <span class="font-bold text-xs text-slate-900 dark:text-white block">{{ ch.name }}</span>
                  <span class="text-[10px] text-slate-500 dark:text-slate-400 block">{{ ch.group }}</span>
                </div>
              </div>
              <div class="text-right text-xs font-mono">
                <span class="font-bold text-slate-900 dark:text-white block">{{ formatRupiah(ch.totalAmount) }}</span>
                <span v-if="ch.totalFee > 0" class="text-[10px] text-slate-500 dark:text-slate-400 block">+Admin {{ formatRupiah(ch.totalFee) }}</span>
              </div>
            </label>
          </div>
        </div>

        <!-- Action Button -->
        <div class="flex items-center justify-end gap-2.5 pt-3 border-t border-slate-200 dark:border-[#24346E]">
          <button
            type="button"
            @click="emit('close')"
            class="px-4 py-2 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold transition-colors cursor-pointer"
          >
            Batal
          </button>
          <button
            type="button"
            @click="handleGeneratePayment"
            :disabled="creatingPayment || channels.length === 0"
            class="px-5 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-bold text-xs transition-colors disabled:opacity-50 flex items-center gap-1.5 shadow-sm cursor-pointer"
          >
            <Zap class="w-3.5 h-3.5" />
            <span>{{ creatingPayment ? 'Memproses...' : 'Lanjutkan Pembayaran' }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
