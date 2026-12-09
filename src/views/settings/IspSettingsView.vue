<script setup>
import { ref, onMounted } from 'vue'
import { Landmark, Save, RefreshCw, Upload, Trash2 } from '@lucide/vue'
import { getIspSettings, updateIspSettings } from '../../api/reports.js'
import { useToastStore } from '../../stores/toast.js'
import { useBrandingStore } from '../../stores/branding.js'

const toast = useToastStore()
const branding = useBrandingStore()
const MAX_LOGO_BYTES = 350 * 1024

function onLogoFile(e, field) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  if (!['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml'].includes(file.type)) {
    toast.error('Format logo harus PNG, JPG, WEBP, atau SVG.')
    return
  }
  if (file.size > MAX_LOGO_BYTES) {
    toast.error('Ukuran logo maksimal 350KB.')
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    form.value[field] = reader.result
  }
  reader.readAsDataURL(file)
}
const loading = ref(true)
const saving = ref(false)
const form = ref({})

async function load() {
  loading.value = true
  try {
    form.value = await getIspSettings()
  } catch (e) {
    toast.error(e.message || 'Gagal memuat profil ISP.')
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    form.value = await updateIspSettings({
      ...form.value,
      bhpUsoRate: Number(form.value.bhpUsoRate) || 0,
      defaultIspShare: Number(form.value.defaultIspShare) || 0,
    })
    branding.set(form.value)
    toast.success('Profil ISP berhasil disimpan.')
  } catch (e) {
    toast.error(e.message || 'Gagal menyimpan profil ISP.')
  } finally {
    saving.value = false
  }
}

onMounted(load)

const inputClass =
  'w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all'
const labelClass = 'block text-xs font-semibold text-slate-700 mb-1.5'
</script>

<template>
  <div class="w-full space-y-5">
    <div>
      <h1 class="text-2xl font-bold text-slate-900 tracking-tight flex items-center gap-2.5">
        <Landmark class="w-7 h-7 text-blue-600" />
        Profil ISP
      </h1>
      <p class="text-sm text-slate-500 mt-1">
        Identitas ISP pemilik server ini. Semua tenant adalah reseller ISP ini; data di sini dipakai di rekap bulanan
        seluruh reseller. Persentase bagi hasil per reseller diatur di halaman detail masing-masing tenant.
      </p>
    </div>

    <div v-if="loading" class="flex items-center gap-2 text-sm text-slate-500">
      <RefreshCw class="w-4 h-4 animate-spin" /> Memuat...
    </div>

    <form v-else @submit.prevent="save" class="space-y-5">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-5 items-start">
        <div class="space-y-5">
          <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5 space-y-4">
            <h3 class="text-sm font-bold text-slate-900 pb-3 border-b border-slate-100">Identitas</h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label :class="labelClass">Nama ISP (badan usaha)</label>
                <input v-model="form.ispName" :class="inputClass" placeholder="contoh: PT Contoh Net Indonesia" />
              </div>
              <div>
                <label :class="labelClass">Kota Tanda Tangan</label>
                <input v-model="form.place" :class="inputClass" placeholder="Jakarta" />
              </div>
              <div class="md:col-span-2">
                <label :class="labelClass">Judul Rekap</label>
                <input v-model="form.recapTitle" :class="inputClass" />
              </div>
            </div>
          </section>

          <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5 space-y-4">
            <div class="pb-3 border-b border-slate-100">
              <h3 class="text-sm font-bold text-slate-900">Logo Aplikasi</h3>
              <p class="text-xs text-slate-500 mt-0.5">
                Tampil di sidebar, halaman login admin, portal pelanggan, dan ikon tab browser.
                Jika tidak di-upload, aplikasi memakai logo Onebit bawaan.
              </p>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div v-for="slot in [
                { field: 'logo', label: 'Logo Utama (mode terang)', bg: 'bg-white', fallback: '/onebit-logo-dark.png' },
                { field: 'logoDark', label: 'Logo Mode Gelap (opsional)', bg: 'bg-slate-900', fallback: form.logo || '/onebit-logo-white.png' },
              ]" :key="slot.field">
                <label :class="labelClass">{{ slot.label }}</label>
                <div class="h-24 rounded-xl border border-dashed border-slate-300 flex items-center justify-center overflow-hidden p-3" :class="slot.bg">
                  <img :src="form[slot.field] || slot.fallback" alt="Logo" class="max-h-full max-w-full object-contain" :class="form[slot.field] ? '' : 'opacity-40'" />
                </div>
                <div class="flex flex-wrap items-center gap-2 mt-2">
                  <label class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 hover:bg-slate-50 text-slate-700 text-xs font-semibold px-3 py-1.5 cursor-pointer transition-colors">
                    <Upload class="w-3.5 h-3.5" /> Upload
                    <input type="file" accept="image/png,image/jpeg,image/webp,image/svg+xml" class="hidden" @change="onLogoFile($event, slot.field)" />
                  </label>
                  <button
                    v-if="form[slot.field]"
                    type="button"
                    class="inline-flex items-center gap-1 rounded-lg text-rose-600 hover:bg-rose-50 text-xs font-medium px-2.5 py-1.5 transition-colors"
                    @click="form[slot.field] = ''"
                  >
                    <Trash2 class="w-3.5 h-3.5" /> Hapus
                  </button>
                  <span class="text-[11px] text-slate-400">{{ form[slot.field] ? '' : 'Belum di-upload (pakai bawaan)' }}</span>
                </div>
              </div>
            </div>
            <p class="text-[11px] text-slate-400">
              PNG, JPG, WEBP, atau SVG, maks. 350KB. Disarankan logo horizontal dengan latar transparan.
              Logo mode gelap dipakai saat tema gelap; jika kosong, logo utama yang dipakai.
            </p>
          </section>
        </div>
        <div class="space-y-5">
          <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5 space-y-4">
            <h3 class="text-sm font-bold text-slate-900 pb-3 border-b border-slate-100">Bagi Hasil & Biaya Regulasi</h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label :class="labelClass">BHP & USO (%)</label>
                <input v-model.number="form.bhpUsoRate" type="number" min="0" max="100" step="0.01" :class="inputClass" />
                <p class="mt-1 text-[11px] text-slate-500">Dipotong dari total penerimaan sebelum bagi hasil.</p>
              </div>
              <div>
                <label :class="labelClass">Default Bagian ISP (%)</label>
                <input v-model.number="form.defaultIspShare" type="number" min="0" max="100" step="0.01" :class="inputClass" />
                <p class="mt-1 text-[11px] text-slate-500">
                  Untuk reseller yang tidak punya persentase khusus. Reseller mendapat {{ Math.round((100 - (Number(form.defaultIspShare) || 0)) * 100) / 100 }}%.
                </p>
              </div>
            </div>
          </section>

          <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5 space-y-4">
            <h3 class="text-sm font-bold text-slate-900 pb-3 border-b border-slate-100">Penandatangan Pihak ISP</h3>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label :class="labelClass">Nama</label>
                <input v-model="form.signerName" :class="inputClass" />
              </div>
              <div>
                <label :class="labelClass">Jabatan</label>
                <input v-model="form.signerTitle" :class="inputClass" placeholder="Finance" />
              </div>
            </div>
          </section>
        </div>
      </div>

      <div class="flex justify-end">
        <button
          type="submit"
          :disabled="saving"
          class="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-sm font-bold shadow-sm disabled:opacity-50"
        >
          <Save class="w-4 h-4" />
          {{ saving ? 'Menyimpan...' : 'Simpan Profil ISP' }}
        </button>
      </div>
    </form>
  </div>
</template>
