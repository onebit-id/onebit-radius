<script setup>
import { ref, computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { FileSpreadsheet, X, Download, RefreshCw, Files, Lock } from '@lucide/vue'
import { getRekapSettings, exportRekapBulanan, exportRekapAll } from '../../api/reports.js'
import { useAuthStore } from '../../stores/auth.js'
import { useToastStore } from '../../stores/toast.js'

const props = defineProps({ show: Boolean })
const emit = defineEmits(['close'])
const auth = useAuthStore()
const toast = useToastStore()

const ROMAN = ['', 'I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'XI', 'XII']

function previousMonth() {
  const d = new Date()
  d.setDate(1)
  d.setMonth(d.getMonth() - 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}
function today() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const loading = ref(false)
const exporting = ref('') // '', 'one', 'all'
const settings = ref({})
const month = ref(previousMonth())
const basis = ref('period')
const onlyPaid = ref(true)
const reportDate = ref(today())
const recapNumber = ref('')
const adjustment = ref(0)
const prevCorrection = ref(0)
const resellerPayment = ref('')

const isSuperadmin = computed(() => auth.role === 'superadmin')
const tenantLinkId = computed(() => {
  if (!isSuperadmin.value) return auth.tenantId
  const t = localStorage.getItem('selected_tenant_id')
  return t && t !== 'all' ? t : null
})
const resellerShare = computed(() => Math.round((100 - Number(settings.value.ispShare || 0)) * 100) / 100)

function defaultRecapNumber() {
  const [y, m] = month.value.split('-').map(Number)
  const prefix = (settings.value.recapPrefix || '').replace(/\/+$/, '')
  return `${prefix ? prefix + '/' : ''}${ROMAN[m] || ''}/${y}`
}

watch(month, () => {
  recapNumber.value = defaultRecapNumber()
})

watch(
  () => props.show,
  async (open) => {
    if (!open) return
    loading.value = true
    try {
      settings.value = await getRekapSettings()
      recapNumber.value = defaultRecapNumber()
    } catch (e) {
      toast.error(e.message || 'Gagal memuat pengaturan rekap.')
      emit('close')
    } finally {
      loading.value = false
    }
  },
  { immediate: true }
)

function monthlyPayload() {
  return {
    month: month.value,
    basis: basis.value,
    onlyPaid: onlyPaid.value,
    reportDate: reportDate.value,
  }
}

async function run(kind) {
  exporting.value = kind
  try {
    if (kind === 'all') {
      await exportRekapAll(monthlyPayload())
      toast.success('Rekap semua reseller berhasil diunduh.')
    } else {
      await exportRekapBulanan({
        ...monthlyPayload(),
        recapNumber: recapNumber.value,
        adjustment: Number(adjustment.value) || 0,
        prevCorrection: Number(prevCorrection.value) || 0,
        resellerPayment: resellerPayment.value === '' || resellerPayment.value === null ? null : Number(resellerPayment.value),
      })
      toast.success('File rekap bulanan berhasil diunduh.')
    }
    emit('close')
  } catch (e) {
    toast.error(e.message || 'Gagal export rekap bulanan.')
  } finally {
    exporting.value = ''
  }
}

const inputCls =
  'w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all'
const labelCls = 'block text-xs font-semibold text-slate-700 mb-1'
</script>

<template>
  <div v-if="show" class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/40 backdrop-blur-sm">
    <div class="bg-white border border-slate-200 rounded-2xl max-w-2xl w-full shadow-2xl flex flex-col max-h-[92vh]">
      <div class="flex items-center justify-between border-b border-slate-200 px-6 py-4">
        <h3 class="text-lg font-bold text-slate-900 flex items-center gap-2">
          <FileSpreadsheet class="w-5 h-5 text-emerald-600" />
          Export Rekap Bulanan Reseller (Excel)
        </h3>
        <button @click="emit('close')" class="text-slate-400 hover:text-slate-700">
          <X class="w-5 h-5" />
        </button>
      </div>

      <div v-if="loading" class="p-10 flex justify-center text-slate-500 text-sm gap-2">
        <RefreshCw class="w-4 h-4 animate-spin" /> Memuat pengaturan...
      </div>

      <form v-else @submit.prevent="run('one')" class="overflow-y-auto px-6 py-4 space-y-5 text-sm">
        <!-- Ringkasan kontrak (read-only) -->
        <section class="rounded-xl border border-slate-200 bg-slate-50 p-4 space-y-2">
          <div class="flex items-center justify-between">
            <p class="text-xs font-bold uppercase tracking-wide text-slate-500 flex items-center gap-1.5">
              <Lock class="w-3 h-3" /> Data Kontrak
            </p>
            <div class="flex gap-3 text-xs">
              <RouterLink v-if="isSuperadmin" to="/isp-settings" class="text-blue-600 hover:underline" @click="emit('close')">Profil ISP</RouterLink>
              <RouterLink v-if="tenantLinkId" :to="`/tenants/${tenantLinkId}`" class="text-blue-600 hover:underline" @click="emit('close')">Kontrak Reseller</RouterLink>
            </div>
          </div>
          <dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
            <div class="col-span-2">
              <dt class="text-slate-500">ISP</dt>
              <dd class="font-semibold text-slate-900">{{ settings.ispName || '— belum diisi —' }}</dd>
            </div>
            <div class="col-span-2">
              <dt class="text-slate-500">Reseller</dt>
              <dd class="font-semibold text-slate-900">{{ settings.tenantSelected ? settings.resellerName : 'Semua reseller' }}</dd>
            </div>
            <div>
              <dt class="text-slate-500">BHP & USO</dt>
              <dd class="font-semibold text-slate-900">{{ settings.bhpUsoRate }}%</dd>
            </div>
            <template v-if="settings.tenantSelected">
              <div>
                <dt class="text-slate-500">Bagian ISP</dt>
                <dd class="font-semibold text-slate-900">{{ settings.ispShare }}%</dd>
              </div>
              <div>
                <dt class="text-slate-500">Bagian Reseller</dt>
                <dd class="font-semibold text-emerald-700">{{ resellerShare }}%</dd>
              </div>
            </template>
          </dl>
          <p v-if="isSuperadmin && !settings.tenantSelected" class="text-[11px] text-slate-500">
            Pilih tenant di switcher untuk export satu reseller, atau unduh rekap gabungan semua reseller di bawah.
          </p>
        </section>

        <!-- Periode -->
        <section class="space-y-3">
          <p class="text-xs font-bold uppercase tracking-wide text-slate-500">Periode</p>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <label :class="labelCls">Bulan</label>
              <input v-model="month" type="month" :class="inputCls" required />
            </div>
            <div>
              <label :class="labelCls">Dasar Data</label>
              <select v-model="basis" :class="inputCls">
                <option value="period">Periode tagihan di bulan ini</option>
                <option value="paid">Pembayaran diterima di bulan ini</option>
              </select>
            </div>
            <div>
              <label :class="labelCls">Tanggal Rekap</label>
              <input v-model="reportDate" type="date" :class="inputCls" required />
            </div>
          </div>
          <label v-if="basis === 'period'" class="flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
            <input v-model="onlyPaid" type="checkbox" class="w-4 h-4 rounded border-slate-300" />
            Hanya tagihan lunas
          </label>
        </section>

        <!-- Rekonsiliasi bulan ini (per reseller) -->
        <section v-if="settings.tenantSelected" class="space-y-3 border-t border-slate-200 pt-4">
          <p class="text-xs font-bold uppercase tracking-wide text-slate-500">Rekonsiliasi Bulan Ini</p>
          <div>
            <label :class="labelCls">Nomor Rekap</label>
            <input v-model="recapNumber" type="text" :class="inputCls" />
          </div>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <label :class="labelCls">Penyesuaian / Refund (Rp)</label>
              <input v-model.number="adjustment" type="number" step="1" :class="inputCls" />
            </div>
            <div>
              <label :class="labelCls">Koreksi Periode Lalu (Rp)</label>
              <input v-model.number="prevCorrection" type="number" step="1" :class="inputCls" />
            </div>
            <div>
              <label :class="labelCls">Pembayaran Reseller (Rp)</label>
              <input v-model="resellerPayment" type="number" step="1" placeholder="= total hak reseller" :class="inputCls" />
            </div>
          </div>
        </section>

        <div class="flex flex-wrap items-center justify-end gap-3 pt-3 border-t border-slate-200">
          <button
            type="button"
            @click="emit('close')"
            class="px-4 py-2 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-sm font-semibold transition-colors"
          >
            Batal
          </button>
          <button
            v-if="settings.canExportAll"
            type="button"
            :disabled="!!exporting"
            @click="run('all')"
            class="px-4 py-2 rounded-lg bg-white border border-emerald-300 hover:bg-emerald-50 text-emerald-800 text-sm font-bold transition-colors disabled:opacity-50 inline-flex items-center gap-2"
          >
            <RefreshCw v-if="exporting === 'all'" class="w-4 h-4 animate-spin" />
            <Files v-else class="w-4 h-4" />
            Semua Reseller
          </button>
          <button
            v-if="settings.tenantSelected"
            type="submit"
            :disabled="!!exporting"
            class="px-4 py-2 rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white text-sm font-bold shadow-sm transition-colors disabled:opacity-50 inline-flex items-center gap-2"
          >
            <RefreshCw v-if="exporting === 'one'" class="w-4 h-4 animate-spin" />
            <Download v-else class="w-4 h-4" />
            {{ exporting === 'one' ? 'Menyiapkan...' : 'Download Rekap' }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
