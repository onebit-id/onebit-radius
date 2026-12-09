<script setup>
import { ref, computed, watch } from 'vue'
import { Handshake, Save, Lock } from '@lucide/vue'
import { getTenantRekap, updateTenantRekap } from '../../api/reports.js'
import { useToastStore } from '../../stores/toast.js'

const props = defineProps({ tenantId: { type: [String, Number], required: true } })
const toast = useToastStore()

const loading = ref(true)
const saving = ref(false)
const data = ref(null)
const form = ref({})
const useDefaultShare = ref(true)

const effectiveIspShare = computed(() => {
  if (!data.value) return 0
  if (!data.value.canEditShare) return data.value.ispShare
  return useDefaultShare.value ? data.value.defaultIspShare : Number(form.value.customIspShare) || 0
})
const resellerShare = computed(() => Math.round((100 - effectiveIspShare.value) * 100) / 100)

function toForm(d) {
  data.value = d
  form.value = {
    resellerName: d.resellerName ?? '',
    recapPrefix: d.recapPrefix ?? '',
    resellerSignerName: d.resellerSignerName ?? '',
    resellerSignerTitle: d.resellerSignerTitle ?? '',
    customIspShare: d.customIspShare ?? d.defaultIspShare,
  }
  useDefaultShare.value = d.customIspShare === null || d.customIspShare === undefined
}

async function load() {
  loading.value = true
  try {
    toForm(await getTenantRekap(props.tenantId))
  } catch (e) {
    toast.error(e.message || 'Gagal memuat kontrak reseller.')
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    const payload = {
      resellerName: form.value.resellerName,
      recapPrefix: form.value.recapPrefix,
      resellerSignerName: form.value.resellerSignerName,
      resellerSignerTitle: form.value.resellerSignerTitle,
    }
    if (data.value.canEditShare) {
      payload.customIspShare = useDefaultShare.value ? null : Number(form.value.customIspShare)
    }
    toForm(await updateTenantRekap(props.tenantId, payload))
    toast.success('Kontrak reseller berhasil disimpan.')
  } catch (e) {
    toast.error(e.message || 'Gagal menyimpan kontrak reseller.')
  } finally {
    saving.value = false
  }
}

watch(() => props.tenantId, (id) => id && load(), { immediate: true })

const inputClass =
  'w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all'
const labelClass = 'block text-xs font-semibold text-slate-700 mb-1.5'
</script>

<template>
  <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5">
    <div class="flex items-center justify-between gap-2 mb-4 pb-3 border-b border-slate-100">
      <div class="flex items-center gap-2">
        <Handshake class="w-4 h-4 text-blue-600" />
        <h3 class="text-sm font-bold text-slate-900">Kontrak Reseller (Rekap Bulanan)</h3>
      </div>
      <button
        v-if="data"
        type="button"
        :disabled="saving"
        @click="save"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-semibold text-white bg-blue-600 hover:bg-blue-500 rounded-lg disabled:opacity-50"
      >
        <Save class="w-3.5 h-3.5" />
        {{ saving ? 'Menyimpan...' : 'Simpan Kontrak' }}
      </button>
    </div>

    <p v-if="loading" class="text-xs text-slate-500">Memuat...</p>

    <div v-else-if="data" class="grid grid-cols-1 md:grid-cols-2 gap-5">
      <!-- Bagi hasil -->
      <div class="space-y-3">
        <p class="text-xs font-bold uppercase tracking-wide text-slate-500 flex items-center gap-1.5">
          Bagi Hasil
          <Lock v-if="!data.canEditShare" class="w-3 h-3" />
        </p>
        <template v-if="data.canEditShare">
          <label class="flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
            <input v-model="useDefaultShare" type="checkbox" class="w-4 h-4 rounded border-slate-300" />
            Ikuti default ISP ({{ data.defaultIspShare }}% ISP)
          </label>
          <div v-if="!useDefaultShare">
            <label :class="labelClass">Persentase ISP (%)</label>
            <input v-model.number="form.customIspShare" type="number" min="0" max="100" step="0.01" :class="inputClass" />
          </div>
        </template>
        <div class="grid grid-cols-2 gap-3">
          <div class="rounded-lg bg-slate-50 border border-slate-200 p-3">
            <p class="text-[11px] text-slate-500">Bagian ISP</p>
            <p class="text-lg font-bold text-slate-900">{{ effectiveIspShare }}%</p>
          </div>
          <div class="rounded-lg bg-emerald-50 border border-emerald-200 p-3">
            <p class="text-[11px] text-emerald-700">Bagian Reseller</p>
            <p class="text-lg font-bold text-emerald-800">{{ resellerShare }}%</p>
          </div>
        </div>
        <p v-if="!data.canEditShare" class="text-[11px] text-slate-500">
          Persentase bagi hasil ditetapkan oleh ISP dan tidak dapat diubah dari akun reseller.
        </p>
      </div>

      <!-- Identitas reseller -->
      <div class="space-y-3">
        <p class="text-xs font-bold uppercase tracking-wide text-slate-500">Identitas di Rekap</p>
        <div>
          <label :class="labelClass">Nama Reseller</label>
          <input v-model="form.resellerName" :class="inputClass" placeholder="contoh: ContohNet (Budi Santoso)" />
        </div>
        <div>
          <label :class="labelClass">Prefix Nomor Rekap</label>
          <input v-model="form.recapPrefix" :class="inputClass" placeholder="contoh: 01/RKP-01/3DATA" />
          <p class="mt-1 text-[11px] text-slate-500">Bulan romawi & tahun ditambahkan otomatis, mis. …/XI/2026.</p>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label :class="labelClass">Penandatangan</label>
            <input v-model="form.resellerSignerName" :class="inputClass" placeholder="Nama" />
          </div>
          <div>
            <label :class="labelClass">Label</label>
            <input v-model="form.resellerSignerTitle" :class="inputClass" placeholder="RESELLER" />
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
