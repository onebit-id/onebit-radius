<script setup>
import { ref, onMounted, computed } from 'vue'
import DataTable from '../../components/ui/DataTable.vue'
import Badge from '../../components/ui/Badge.vue'
import { list, create, update, remove } from '../../api/hotspotProfiles.js'
import { list as listNas } from '../../api/nas.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const columns = [
  { key: 'name', label: 'Profile Name' },
  { key: 'price', label: 'Harga' },
  { key: 'validitySeconds', label: 'Masa Aktif' },
  { key: 'sharedUsers', label: 'Shared Users' },
  { key: 'nasName', label: 'NAS' },
  { key: 'rateLimit', label: 'Rate Limit' },
  { key: 'status', label: 'Status' },
]

const computedColumns = computed(() => {
  if (auth.role === 'superadmin') {
    return [
      { key: 'tenantName', label: 'Tenant' },
      ...columns,
    ]
  }
  return columns
})

const rows = ref([])
const nasList = ref([])
const tenants = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)

const canAdd = computed(() => auth.role !== 'viewer' && nasList.value.length > 0)
const blockedMessage = computed(() =>
  auth.role === 'viewer'
    ? 'Anda hanya memiliki akses baca (read-only).'
    : 'Tambahkan NAS terlebih dahulu sebelum membuat Profile.',
)
const viewerFields = computed(() => (auth.role === 'viewer' ? [] : editFields.value))

const statusOptions = [
  { value: 'Active', label: 'Active' },
  { value: 'Disabled', label: 'Disabled' },
]

const validityOptions = [
  { value: 3600, label: '1 Jam' },
  { value: 7200, label: '2 Jam' },
  { value: 18000, label: '5 Jam' },
  { value: 43200, label: '12 Jam' },
  { value: 86400, label: '1 Hari (24 Jam)' },
  { value: 259200, label: '3 Hari' },
  { value: 604800, label: '7 Hari (1 Minggu)' },
  { value: 2592000, label: '30 Hari (1 Bulan)' },
]

const addFields = computed(() => {
  const fields = []
  if (auth.role === 'superadmin') {
    fields.push({
      key: 'tenantId',
      label: 'Tenant',
      type: 'select',
      default: tenants.value[0]?.id ?? '',
      options: tenants.value.map((t) => ({ value: t.id, label: t.name })),
    })
  }
  fields.push(
    { key: 'name', label: 'Profile Name', type: 'text' },
    { key: 'price', label: 'Harga (Rp)', type: 'number', default: 5000 },
    {
      key: 'validitySeconds',
      label: 'Masa Aktif Voucher',
      type: 'select',
      default: 86400,
      options: validityOptions,
    },
    {
      key: 'sharedUsers',
      label: 'Batas Perangkat (Shared Users)',
      type: 'number',
      default: 1,
      help: 'Jumlah perangkat yang dapat login bersamaan dengan 1 voucher.',
    },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    { key: 'download', label: 'Download (Mbps)', type: 'number', default: 3 },
    { key: 'upload', label: 'Upload (Mbps)', type: 'number', default: 2 },
    { key: 'status', label: 'Status', type: 'select', default: 'Active', options: statusOptions },
  )
  return fields
})

const editFields = computed(() => {
  const fields = []
  if (auth.role === 'superadmin') {
    fields.push({
      key: 'tenantId',
      label: 'Tenant',
      type: 'select',
      default: tenants.value[0]?.id ?? '',
      options: tenants.value.map((t) => ({ value: t.id, label: t.name })),
    })
  }
  fields.push(
    { key: 'name', label: 'Profile Name', type: 'text' },
    { key: 'price', label: 'Harga (Rp)', type: 'number', default: 5000 },
    {
      key: 'validitySeconds',
      label: 'Masa Aktif Voucher',
      type: 'select',
      default: 86400,
      options: validityOptions,
    },
    {
      key: 'sharedUsers',
      label: 'Batas Perangkat (Shared Users)',
      type: 'number',
      default: 1,
    },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    { key: 'rateLimit', label: 'Rate Limit', type: 'text' },
    { key: 'status', label: 'Status', type: 'select', default: 'Active', options: statusOptions },
  )
  return fields
})

function formatMbps(mbps) {
  const n = Number(mbps)
  if (n >= 1) {
    return `${Number(n.toFixed(2))}M`
  }
  return `${Math.round(n * 1024)}k`
}

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0
  }).format(val)
}

function formatDuration(seconds) {
  if (!seconds || seconds <= 0) return '24 Jam'
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  if (d > 0) return `${d} Hari`
  if (h > 0) return `${h} Jam`
  return `${m} Menit`
}

async function refresh() {
  loading.value = true
  error.value = null
  try {
    const promises = [list(), listNas()]
    if (auth.role === 'superadmin') {
      promises.push(listTenants())
    }
    const [profileData, nasData, tenantData] = await Promise.all(promises)
    rows.value = profileData
    nasList.value = nasData
    if (tenantData) tenants.value = tenantData
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function handleAdd(formModel) {
  submitting.value = true
  error.value = null
  try {
    await create({
      name: formModel.name,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
      price: Number(formModel.price),
      nasId: Number(formModel.nasId),
      validitySeconds: Number(formModel.validitySeconds || 86400),
      sharedUsers: Number(formModel.sharedUsers || 1),
      rateLimit: `${formatMbps(formModel.download)}/${formatMbps(formModel.upload)}`,
      status: formModel.status,
    })
    await refresh()
  } catch (e) {
    error.value = e.message
  } finally {
    submitting.value = false
  }
}

async function handleEdit(id, formModel) {
  submitting.value = true
  try {
    await update(id, {
      ...formModel,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
      nasId: Number(formModel.nasId),
      price: Number(formModel.price),
      validitySeconds: Number(formModel.validitySeconds || 86400),
      sharedUsers: Number(formModel.sharedUsers || 1),
    })
    await refresh()
  } catch (e) {
    error.value = e.message
  } finally {
    submitting.value = false
  }
}

async function handleDelete(id) {
  try {
    await remove(id)
    await refresh()
  } catch (e) {
    error.value = e.message
  }
}

onMounted(refresh)
</script>

<template>
  <div>
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">Paket Hotspot Voucher</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <p v-else-if="loading" class="text-xs text-zinc-500 mb-3">Memuat...</p>
    <DataTable
      title="Paket Hotspot Voucher"
      :columns="computedColumns"
      :rows="rows"
      :fields="viewerFields"
      :add-fields="addFields"
      :edit-fields="editFields"
      :submitting="submitting"
      :can-add="canAdd"
      :loading="loading"
      :blocked-message="blockedMessage"
      @add="handleAdd"
      @edit="handleEdit"
      @delete="handleDelete"
    >
      <template #cell-tenantName="{ value, row }">
        <span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-zinc-100 text-zinc-700 border border-zinc-200">
          {{ value || row.tenantName || 'Default Tenant' }}
        </span>
      </template>
      <template #cell-name="{ value }">
        <span class="font-medium text-zinc-900">{{ value }}</span>
      </template>
      <template #cell-price="{ value }">
        <span class="font-medium text-zinc-900 tabular-nums">{{ formatRupiah(value) }}</span>
      </template>
      <template #cell-validitySeconds="{ value }">
        <span class="text-xs font-semibold text-amber-800 bg-amber-50 px-2 py-0.5 rounded border border-amber-200">
          {{ formatDuration(value) }}
        </span>
      </template>
      <template #cell-sharedUsers="{ value }">
        <span class="text-xs text-slate-600 font-medium">{{ value || 1 }} Device</span>
      </template>
      <template #cell-status="{ value }">
        <Badge :variant="value === 'Active' ? 'success' : 'danger'">{{ value }}</Badge>
      </template>
    </DataTable>
  </div>
</template>
