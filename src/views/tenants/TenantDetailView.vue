<script setup>
import { ref, computed, watch } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import { ArrowLeft, Building2, Upload, Trash2, Save, Globe, KeyRound, MapPin, Percent } from '@lucide/vue'
import Badge from '../../components/ui/Badge.vue'
import WhatsappPanel from '../../components/whatsapp/WhatsappPanel.vue'
import ResellerContractPanel from '../../components/tenants/ResellerContractPanel.vue'
import { get, update } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'
import { useTenantStore } from '../../stores/tenant.js'
import { useToastStore } from '../../stores/toast.js'

const route = useRoute()
const auth = useAuthStore()
const tenantStore = useTenantStore()
const toast = useToastStore()

const isSuperadmin = computed(() => auth.role === 'superadmin')
const MAX_LOGO_BYTES = 350 * 1024

const tenant = ref(null)
const form = ref({})
const loading = ref(true)
const saving = ref(false)
const error = ref(null)

const displayName = computed(() => form.value.brandName || form.value.name || '-')

const formattedCreatedAt = computed(() => {
  if (!tenant.value?.createdAt) return ''
  const d = new Date(tenant.value.createdAt)
  if (Number.isNaN(d.getTime())) return tenant.value.createdAt
  return d.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
})

function toForm(t) {
  return {
    name: t.name ?? '',
    status: t.status ?? 'Active',
    brandName: t.brandName ?? '',
    logo: t.logo ?? '',
    address: t.address ?? '',
    city: t.city ?? '',
    phone: t.phone ?? '',
    email: t.email ?? '',
    website: t.website ?? '',
    taxId: t.taxId ?? '',
    globalPppoePassword: t.globalPppoePassword ?? '',
    ppnEnabled: Boolean(t.ppnEnabled),
    ppnRate: Number(t.ppnRate) > 0 ? Number(t.ppnRate) : 11,
  }
}

async function load() {
  loading.value = true
  error.value = null
  try {
    tenant.value = await get(route.params.id)
    form.value = toForm(tenant.value)
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function onLogoFile(e) {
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
    form.value.logo = reader.result
  }
  reader.readAsDataURL(file)
}

async function save() {
  saving.value = true
  try {
    const payload = { ...form.value }
    if (!isSuperadmin.value) delete payload.status
    tenant.value = await update(route.params.id, payload)
    form.value = toForm(tenant.value)
    toast.success('Detail profil tenant berhasil disimpan.')
    tenantStore.fetchTenants?.()
  } catch (e) {
    toast.error(e.message || 'Gagal menyimpan perubahan.')
  } finally {
    saving.value = false
  }
}

watch(() => route.params.id, (id) => id && load(), { immediate: true })

const inputClass =
  'w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all'
const labelClass = 'block text-xs font-semibold text-slate-700 mb-1.5'
</script>

<template>
  <div class="w-full">
    <div class="flex items-center justify-between gap-3 mb-5">
      <div>
        <RouterLink
          v-if="isSuperadmin"
          to="/tenants"
          class="inline-flex items-center gap-1.5 text-xs font-medium text-slate-500 hover:text-blue-600 mb-1.5"
        >
          <ArrowLeft class="w-3.5 h-3.5" /> Kembali ke daftar tenant
        </RouterLink>
        <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">
          {{ isSuperadmin ? 'Detail Tenant' : 'Profil & Pengaturan Tenant' }}
        </h1>
      </div>
    </div>

    <!-- Loading Skeleton -->
    <div v-if="loading" class="space-y-5">
      <div class="bg-white rounded-lg border border-zinc-200 p-5 flex items-center gap-4">
        <div class="w-16 h-16 rounded-lg bg-zinc-200 animate-pulse shrink-0"></div>
        <div class="space-y-2 flex-1">
          <div class="h-5 w-48 bg-zinc-200 rounded animate-pulse"></div>
          <div class="h-4 w-32 bg-zinc-100 rounded animate-pulse"></div>
        </div>
      </div>
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div class="lg:col-span-5 h-72 bg-white rounded-lg border border-zinc-200 animate-pulse"></div>
        <div class="lg:col-span-7 h-72 bg-white rounded-lg border border-zinc-200 animate-pulse"></div>
      </div>
    </div>

    <div v-else-if="!tenant && error" class="bg-rose-50 border border-rose-200 text-rose-700 rounded-lg p-4 text-xs">
      {{ error }}
    </div>

    <form v-else-if="tenant" class="space-y-5" @submit.prevent="save">
      <!-- Header Summary Card -->
      <div class="bg-white rounded-lg border border-zinc-200 p-5 flex flex-wrap items-center gap-4">
        <div class="w-16 h-16 rounded-lg border border-zinc-200 bg-zinc-50 flex items-center justify-center overflow-hidden shrink-0">
          <img v-if="form.logo" :src="form.logo" alt="Logo" class="max-w-full max-h-full object-contain" />
          <Building2 v-else class="w-7 h-7 text-zinc-400" />
        </div>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2.5">
            <h2 class="text-lg font-semibold text-zinc-900 truncate">{{ displayName }}</h2>
            <Badge :variant="tenant.status === 'Active' ? 'success' : 'danger'">{{ tenant.status }}</Badge>
          </div>
          <p class="text-xs text-zinc-500 mt-0.5">
            {{ tenant.name }}
            <span v-if="formattedCreatedAt"> &middot; Terdaftar {{ formattedCreatedAt }}</span>
          </p>
        </div>
        <button
          type="submit"
          :disabled="saving"
          class="inline-flex items-center gap-2 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] disabled:opacity-50 text-[var(--btn-primary-text)] text-xs font-medium px-3.5 py-2 transition-colors shrink-0 cursor-pointer"
        >
          <Save class="w-3.5 h-3.5" /> {{ saving ? 'Menyimpan...' : 'Simpan Perubahan' }}
        </button>
      </div>

      <!-- Row 1: Identitas & Brand + Kontak & Alamat -->
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
        <section class="lg:col-span-5 bg-white rounded-xl border border-slate-200 shadow-sm p-5">
          <div class="flex items-center gap-2 mb-4 pb-3 border-b border-slate-100">
            <Globe class="w-4 h-4 text-blue-600" />
            <h3 class="text-sm font-bold text-slate-900">Identitas &amp; Brand</h3>
          </div>

          <div class="space-y-4">
            <div>
              <label :class="labelClass">Nama Tenant / Perusahaan</label>
              <input v-model="form.name" required :class="inputClass" placeholder="PT Contoh Net" />
            </div>
            <div>
              <label :class="labelClass">Nama Brand</label>
              <input v-model="form.brandName" :class="inputClass" placeholder="ContohNet" />
              <p class="mt-1 text-xs text-slate-500">Nama yang tampil pada invoice dan portal pelanggan.</p>
            </div>
            <div>
              <label :class="labelClass">Logo Perusahaan</label>
              <div class="flex items-center gap-3.5">
                <div class="w-20 h-20 rounded-xl border border-dashed border-slate-300 bg-slate-50 flex items-center justify-center overflow-hidden shrink-0">
                  <img v-if="form.logo" :src="form.logo" alt="Logo" class="max-w-full max-h-full object-contain p-1" />
                  <span v-else class="text-[11px] text-slate-400 text-center px-2">Belum ada</span>
                </div>
                <div class="flex flex-col gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <label class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 hover:bg-slate-50 text-slate-700 text-xs font-semibold px-3 py-1.5 cursor-pointer transition-colors">
                      <Upload class="w-3.5 h-3.5" /> Upload Logo
                      <input type="file" accept="image/png,image/jpeg,image/webp,image/svg+xml" class="hidden" @change="onLogoFile" />
                    </label>
                    <button
                      v-if="form.logo"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-lg text-rose-600 hover:bg-rose-50 text-xs font-medium px-2.5 py-1.5 transition-colors"
                      @click="form.logo = ''"
                    >
                      <Trash2 class="w-3.5 h-3.5" /> Hapus
                    </button>
                  </div>
                  <p class="text-[11px] text-slate-400">PNG, JPG, WEBP, atau SVG (maks. 350KB).</p>
                </div>
              </div>
            </div>
            <div v-if="isSuperadmin">
              <label :class="labelClass">Status Tenant</label>
              <select v-model="form.status" :class="inputClass">
                <option value="Active">Active</option>
                <option value="Suspended">Suspended</option>
              </select>
            </div>
          </div>
        </section>

        <section class="lg:col-span-7 bg-white rounded-xl border border-slate-200 shadow-sm p-5">
          <div class="flex items-center gap-2 mb-4 pb-3 border-b border-slate-100">
            <MapPin class="w-4 h-4 text-blue-600" />
            <h3 class="text-sm font-bold text-slate-900">Kontak &amp; Alamat</h3>
          </div>
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="sm:col-span-2">
              <label :class="labelClass">Alamat Lengkap</label>
              <textarea v-model="form.address" rows="3" :class="inputClass" placeholder="Jl. Contoh No. 1"></textarea>
            </div>
            <div>
              <label :class="labelClass">Kota</label>
              <input v-model="form.city" :class="inputClass" placeholder="Jakarta" />
            </div>
            <div>
              <label :class="labelClass">No. Telepon / WhatsApp</label>
              <input v-model="form.phone" :class="inputClass" placeholder="0812xxxx" />
            </div>
            <div>
              <label :class="labelClass">Email</label>
              <input v-model="form.email" type="email" :class="inputClass" placeholder="billing@contoh.net" />
            </div>
            <div>
              <label :class="labelClass">Website</label>
              <input v-model="form.website" :class="inputClass" placeholder="https://contoh.net" />
            </div>
            <div class="sm:col-span-2">
              <label :class="labelClass">NPWP</label>
              <input v-model="form.taxId" :class="inputClass" placeholder="Opsional" />
            </div>
          </div>
        </section>
      </div>

      <!-- Row 2: Pengaturan PPPoE + Pajak & PPN Invoice (Kiri-Kanan) -->
      <div class="grid grid-cols-1 md:grid-cols-2 gap-5 items-stretch">
        <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5">
          <div class="flex items-center gap-2 mb-4 pb-3 border-b border-slate-100">
            <KeyRound class="w-4 h-4 text-blue-600" />
            <h3 class="text-sm font-bold text-slate-900">Pengaturan PPPoE</h3>
          </div>
          <div>
            <label :class="labelClass">Global PPPoE Password</label>
            <input v-model="form.globalPppoePassword" :class="inputClass" placeholder="contoh: 123456" />
            <p class="mt-1.5 text-xs text-slate-500">Password default akun PPPoE pelanggan baru jika dikosongkan.</p>
          </div>
        </section>

        <section class="bg-white rounded-xl border border-slate-200 shadow-sm p-5">
          <div class="flex items-center justify-between gap-2 mb-4 pb-3 border-b border-slate-100">
            <div class="flex items-center gap-2">
              <Percent class="w-4 h-4 text-blue-600" />
              <h3 class="text-sm font-bold text-slate-900">Pajak &amp; PPN Invoice</h3>
            </div>
            <label class="inline-flex items-center gap-2 cursor-pointer select-none">
              <input
                v-model="form.ppnEnabled"
                type="checkbox"
                class="sr-only peer"
              />
              <div class="relative w-9 h-5 bg-slate-200 peer-focus:ring-2 peer-focus:ring-blue-500/30 rounded-full peer peer-checked:bg-blue-600 after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-4"></div>
              <span class="text-xs font-semibold" :class="form.ppnEnabled ? 'text-blue-600' : 'text-slate-500'">
                {{ form.ppnEnabled ? 'Aktif' : 'Nonaktif' }}
              </span>
            </label>
          </div>

          <div class="space-y-3">
            <div>
              <label :class="labelClass">Tarif PPN (%)</label>
              <div class="relative">
                <input
                  v-model.number="form.ppnRate"
                  type="number"
                  min="0"
                  max="100"
                  step="0.1"
                  :disabled="!form.ppnEnabled"
                  :class="[inputClass, !form.ppnEnabled ? 'opacity-50 bg-slate-50 cursor-not-allowed' : '']"
                  placeholder="11"
                />
                <span class="absolute right-3 top-1/2 -translate-y-1/2 text-xs font-semibold text-slate-400">%</span>
              </div>
              <p class="mt-1.5 text-xs text-slate-500 leading-relaxed">
                Jika diaktifkan, setiap invoice baru (otomatis maupun manual) untuk tenant ini akan otomatis ditambahkan PPN sebesar <b>{{ form.ppnRate || 0 }}%</b>.
              </p>
            </div>
          </div>
        </section>
      </div>
    </form>

    <!-- Kept outside the form: its buttons must never submit the profile. -->
    <ResellerContractPanel v-if="tenant" class="mt-5" :tenant-id="route.params.id" />
    <WhatsappPanel v-if="tenant" class="mt-5" :tenant-id="route.params.id" />
  </div>
</template>
