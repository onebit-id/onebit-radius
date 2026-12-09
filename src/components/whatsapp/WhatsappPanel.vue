<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { MessageCircle, QrCode, LogOut, RefreshCw, X, Clock, Gauge } from '@lucide/vue'
import Badge from '../ui/Badge.vue'
import { getState, refresh, login, logout, updateSettings, getOutbox } from '../../api/whatsapp.js'
import { useToastStore } from '../../stores/toast.js'
import { useConfirmStore } from '../../stores/confirm.js'
import { useAuthStore } from '../../stores/auth.js'

const props = defineProps({
  tenantId: { type: [String, Number], required: true },
})

const toast = useToastStore()
const confirm = useConfirmStore()
const auth = useAuthStore()
const isSuperadmin = computed(() => auth.role === 'superadmin')

const state = ref(null)
const outbox = ref([])
const loading = ref(true)
const busy = ref(false)
const showQr = ref(false)
const qr = ref('')
const qrSecondsLeft = ref(0)
let pollTimer = null
let countdownTimer = null

const statusBadge = computed(() => {
  switch (state.value?.status) {
    case 'connected':
      return { variant: 'success', label: 'Terhubung' }
    case 'reconnecting':
      return { variant: 'warning', label: 'Menyambung ulang' }
    default:
      return { variant: 'danger', label: 'Belum terhubung' }
  }
})

const limitsText = computed(() => {
  const l = state.value?.limits
  if (!l) return ''
  const gap = l.jitterSec > 0 ? `${l.minIntervalSec}–${l.minIntervalSec + l.jitterSec} detik` : `${l.minIntervalSec} detik`
  const hours = l.sendWindow
    ? `jam kirim ${pad(l.sendStartHour)}:00–${pad(l.sendEndHour)}:00 WIB`
    : 'kirim kapan saja (24 jam)'
  return `Jeda ${gap} per pesan · maks. ${l.hourlyLimit}/jam · ${l.dailyLimit}/hari · ${hours}`
})

const outboxStatus = {
  pending: { variant: 'info', label: 'Antre' },
  sending: { variant: 'warning', label: 'Mengirim' },
  sent: { variant: 'success', label: 'Terkirim' },
  failed: { variant: 'danger', label: 'Gagal' },
  skipped: { variant: 'neutral', label: 'Dilewati' },
}

function pad(n) {
  return String(n).padStart(2, '0')
}

async function load() {
  try {
    const [s, o] = await Promise.all([getState(props.tenantId), getOutbox(props.tenantId)])
    state.value = s
    outbox.value = o
  } catch (e) {
    toast.error(e.message || 'Gagal memuat status WhatsApp.')
  } finally {
    loading.value = false
  }
}

function stopQr() {
  clearInterval(pollTimer)
  clearInterval(countdownTimer)
  pollTimer = countdownTimer = null
  showQr.value = false
  qr.value = ''
}

async function fetchQr() {
  const res = await login(props.tenantId)
  if (res.connected) {
    stopQr()
    toast.success('WhatsApp sudah terhubung.')
    await load()
    return
  }
  qr.value = res.qr
  qrSecondsLeft.value = res.durationSec || 30
}

async function startLogin() {
  busy.value = true
  try {
    await fetchQr()
    if (!qr.value) return
    showQr.value = true
    // QR codes expire quickly: count down, fetch a new one when it runs out,
    // and poll the status so the dialog closes as soon as the phone links.
    countdownTimer = setInterval(async () => {
      qrSecondsLeft.value -= 1
      if (qrSecondsLeft.value <= 0) {
        try {
          await fetchQr()
        } catch (e) {
          toast.error(e.message)
          stopQr()
        }
      }
    }, 1000)
    pollTimer = setInterval(async () => {
      try {
        const s = await refresh(props.tenantId)
        state.value = s
        if (s.status === 'connected') {
          stopQr()
          toast.success('WhatsApp berhasil terhubung.')
          await load()
        }
      } catch {
        // keep polling; transient errors are expected while pairing
      }
    }, 3000)
  } catch (e) {
    toast.error(e.message || 'Gagal mengambil QR login.')
  } finally {
    busy.value = false
  }
}

async function doLogout() {
  const ok = await confirm.ask({
    title: 'Putuskan WhatsApp?',
    message: 'Nomor ini akan dikeluarkan dari sistem. Pesan di antrean akan tertahan sampai WhatsApp dihubungkan lagi.',
    confirmText: 'Ya, Putuskan',
  })
  if (!ok) return
  busy.value = true
  try {
    state.value = await logout(props.tenantId)
    toast.success('WhatsApp telah diputuskan.')
  } catch (e) {
    toast.error(e.message || 'Gagal memutuskan WhatsApp.')
  } finally {
    busy.value = false
  }
}

async function toggleEnabled() {
  const next = !state.value.enabled
  busy.value = true
  try {
    state.value = await updateSettings(props.tenantId, { enabled: next })
    toast.success(next ? 'Pengiriman invoice otomatis diaktifkan.' : 'Pengiriman invoice otomatis dinonaktifkan.')
    outbox.value = await getOutbox(props.tenantId)
  } catch (e) {
    toast.error(e.message || 'Gagal menyimpan pengaturan.')
  } finally {
    busy.value = false
  }
}

// Superadmin only: turn the 08:00–20:00 WIB window on/off for this tenant.
async function toggleSendWindow() {
  const next = !state.value.limits.sendWindow
  busy.value = true
  try {
    state.value = await updateSettings(props.tenantId, { sendWindow: next })
    toast.success(next ? 'Jam kirim diaktifkan.' : 'Jam kirim dinonaktifkan, pesan bisa dikirim kapan saja.')
  } catch (e) {
    toast.error(e.message || 'Gagal menyimpan pengaturan jam kirim.')
  } finally {
    busy.value = false
  }
}

async function manualRefresh() {
  busy.value = true
  try {
    state.value = await refresh(props.tenantId)
    outbox.value = await getOutbox(props.tenantId)
  } catch (e) {
    toast.error(e.message)
  } finally {
    busy.value = false
  }
}

watch(
  () => props.tenantId,
  () => {
    stopQr()
    loading.value = true
    load()
  },
  { immediate: true }
)
onBeforeUnmount(stopQr)
</script>

<template>
  <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4 pb-3 border-b border-slate-100">
      <div class="flex items-center gap-2">
        <MessageCircle class="w-4 h-4 text-emerald-600" />
        <h3 class="text-sm font-bold text-slate-900">Notifikasi Invoice WhatsApp</h3>
        <Badge v-if="state" :variant="statusBadge.variant">{{ statusBadge.label }}</Badge>
      </div>
      <button
        v-if="state?.configured"
        type="button"
        :disabled="busy"
        class="inline-flex items-center gap-1.5 text-xs font-medium text-slate-500 hover:text-blue-600 disabled:opacity-50"
        @click="manualRefresh"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="busy ? 'animate-spin' : ''" /> Perbarui
      </button>
    </div>

    <div v-if="loading" class="h-24 bg-slate-50 rounded-lg animate-pulse"></div>

    <div v-else-if="state && !state.configured" class="text-sm text-slate-500">
      Integrasi WhatsApp belum diaktifkan di server. Hubungi administrator platform.
    </div>

    <div v-else-if="state" class="space-y-4">
      <div class="grid gap-4 md:grid-cols-2">
        <!-- Connection -->
        <div class="rounded-lg border border-slate-200 p-4 space-y-3">
          <div>
            <p class="text-xs font-semibold text-slate-500">Nomor WhatsApp</p>
            <p class="text-base font-bold text-slate-900">{{ state.phone ? '+' + state.phone : '—' }}</p>
          </div>
          <p v-if="state.lastError" class="text-xs text-rose-600 bg-rose-50 border border-rose-100 rounded-lg px-2.5 py-1.5">
            {{ state.lastError }}
          </p>
          <div class="flex flex-wrap gap-2">
            <button
              v-if="state.status !== 'connected'"
              type="button"
              :disabled="busy"
              class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 text-white text-xs font-semibold px-3 py-1.5"
              @click="startLogin"
            >
              <QrCode class="w-3.5 h-3.5" /> Hubungkan (Scan QR)
            </button>
            <button
              v-else
              type="button"
              :disabled="busy"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 hover:bg-slate-50 disabled:opacity-50 text-slate-700 text-xs font-semibold px-3 py-1.5"
              @click="doLogout"
            >
              <LogOut class="w-3.5 h-3.5" /> Putuskan
            </button>
          </div>
        </div>

        <!-- Auto send -->
        <div class="rounded-lg border border-slate-200 p-4 space-y-3">
          <div class="flex items-start justify-between gap-3">
            <div>
              <p class="text-sm font-semibold text-slate-900">Kirim invoice otomatis</p>
              <p class="text-xs text-slate-500 mt-0.5">
                Invoice bulanan otomatis dikirim mulai H-{{ state.limits.leadDays }} sebelum jatuh tempo. Invoice
                manual hanya dikirim lewat tombol <b>Kirim WA</b> di halaman Tagihan.
              </p>
            </div>
            <label class="inline-flex items-center cursor-pointer select-none shrink-0">
              <input type="checkbox" class="sr-only peer" :checked="state.enabled" :disabled="busy" @change="toggleEnabled" />
              <div class="relative w-9 h-5 bg-slate-200 rounded-full peer peer-checked:bg-emerald-600 after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-4"></div>
            </label>
          </div>
          <div class="flex items-start justify-between gap-3 pt-3 border-t border-slate-100">
            <div>
              <p class="text-sm font-semibold text-slate-900">Batasi jam kirim</p>
              <p class="text-xs text-slate-500 mt-0.5">
                <template v-if="state.limits.sendWindow">
                  Pesan hanya dikirim pukul {{ pad(state.limits.sendStartHour) }}:00–{{ pad(state.limits.sendEndHour) }}:00 WIB.
                </template>
                <template v-else>Nonaktif: pesan dikirim kapan saja (24 jam).</template>
                <span v-if="!isSuperadmin" class="block text-slate-400">Hanya dapat diubah oleh superadmin.</span>
              </p>
            </div>
            <label class="inline-flex items-center select-none shrink-0" :class="isSuperadmin ? 'cursor-pointer' : 'cursor-not-allowed opacity-60'">
              <input
                type="checkbox"
                class="sr-only peer"
                :checked="state.limits.sendWindow"
                :disabled="busy || !isSuperadmin"
                @change="toggleSendWindow"
              />
              <div class="relative w-9 h-5 bg-slate-200 rounded-full peer peer-checked:bg-emerald-600 after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-4"></div>
            </label>
          </div>
          <p class="flex items-start gap-1.5 text-[11px] text-slate-500 leading-relaxed">
            <Gauge class="w-3.5 h-3.5 shrink-0 mt-px" /> {{ limitsText }}. Kelebihan kuota harian otomatis dikirim hari berikutnya.
          </p>
        </div>
      </div>

      <!-- Counters -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <div class="rounded-lg bg-slate-50 border border-slate-100 px-3 py-2">
          <p class="text-[11px] font-semibold text-slate-500">Antrean</p>
          <p class="text-lg font-bold text-slate-900">{{ state.pendingCount }}</p>
        </div>
        <div class="rounded-lg bg-slate-50 border border-slate-100 px-3 py-2">
          <p class="text-[11px] font-semibold text-slate-500">Terkirim hari ini</p>
          <p class="text-lg font-bold text-slate-900">{{ state.sentToday }} <span class="text-xs font-medium text-slate-400">/ {{ state.limits.dailyLimit }}</span></p>
        </div>
        <div class="rounded-lg bg-slate-50 border border-slate-100 px-3 py-2">
          <p class="text-[11px] font-semibold text-slate-500">1 jam terakhir</p>
          <p class="text-lg font-bold text-slate-900">{{ state.sentLastHour }} <span class="text-xs font-medium text-slate-400">/ {{ state.limits.hourlyLimit }}</span></p>
        </div>
        <div class="rounded-lg bg-slate-50 border border-slate-100 px-3 py-2">
          <p class="text-[11px] font-semibold text-slate-500">Gagal (7 hari)</p>
          <p class="text-lg font-bold" :class="state.failedWeek ? 'text-rose-600' : 'text-slate-900'">{{ state.failedWeek }}</p>
        </div>
      </div>

      <!-- Outbox -->
      <div v-if="outbox.length" class="overflow-x-auto rounded-lg border border-slate-200">
        <table class="min-w-full text-xs">
          <thead class="bg-slate-50 text-slate-500">
            <tr>
              <th class="px-3 py-2 text-left font-semibold">Invoice</th>
              <th class="px-3 py-2 text-left font-semibold">Pelanggan</th>
              <th class="px-3 py-2 text-left font-semibold">Jenis</th>
              <th class="px-3 py-2 text-left font-semibold">Status</th>
              <th class="px-3 py-2 text-left font-semibold">Waktu</th>
              <th class="px-3 py-2 text-left font-semibold">Keterangan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-for="item in outbox" :key="item.id">
              <td class="px-3 py-2 font-mono text-slate-700 whitespace-nowrap">{{ item.invoiceNumber || '-' }}</td>
              <td class="px-3 py-2 text-slate-700 whitespace-nowrap">{{ item.customerName || '-' }}</td>
              <td class="px-3 py-2 text-slate-500">{{ item.source === 'manual' ? 'Manual' : 'Otomatis' }}</td>
              <td class="px-3 py-2">
                <Badge :variant="outboxStatus[item.status]?.variant">{{ outboxStatus[item.status]?.label || item.status }}</Badge>
              </td>
              <td class="px-3 py-2 text-slate-500 whitespace-nowrap">{{ item.sentAt || item.createdAt }}</td>
              <td class="px-3 py-2 text-slate-500 max-w-xs truncate" :title="item.lastError || ''">{{ item.lastError || '' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="text-xs text-slate-400">Belum ada pesan di antrean.</p>
    </div>

    <!-- QR dialog -->
    <div v-if="showQr" class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4" @click.self="stopQr">
      <div class="bg-white rounded-xl shadow-xl w-full max-w-sm p-5">
        <div class="flex items-center justify-between mb-3">
          <h4 class="text-sm font-bold text-slate-900">Scan QR dengan WhatsApp</h4>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="stopQr"><X class="w-4 h-4" /></button>
        </div>
        <img :src="qr" alt="QR login WhatsApp" class="w-64 h-64 mx-auto border border-slate-200 rounded-lg" />
        <p class="flex items-center justify-center gap-1.5 text-xs text-slate-500 mt-3">
          <Clock class="w-3.5 h-3.5" /> QR diperbarui dalam {{ qrSecondsLeft }} detik
        </p>
        <ol class="mt-3 text-xs text-slate-600 list-decimal list-inside space-y-1">
          <li>Buka WhatsApp di HP nomor bisnis Anda.</li>
          <li>Ketuk <b>Perangkat tertaut</b> → <b>Tautkan perangkat</b>.</li>
          <li>Arahkan kamera ke QR ini.</li>
        </ol>
      </div>
    </div>
  </section>
</template>
