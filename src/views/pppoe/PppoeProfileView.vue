<script setup>
import { ref, onMounted, computed } from 'vue'
import DataTable from '../../components/ui/DataTable.vue'
import Badge from '../../components/ui/Badge.vue'
import { list, create, update, remove } from '../../api/pppoeProfiles.js'
import { list as listPools } from '../../api/ipPools.js'
import { list as listNas } from '../../api/nas.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const columns = [
  { key: 'name', label: 'Profile Name' },
  { key: 'price', label: 'Harga' },
  { key: 'nasName', label: 'NAS' },
  { key: 'localAddress', label: 'Local Address' },
  { key: 'remotePool', label: 'Remote Pool' },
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
const pools = ref([])
const nasList = ref([])
const tenants = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)

const canAdd = computed(() => auth.role !== 'viewer' && pools.value.length > 0 && nasList.value.length > 0)
const blockedMessage = computed(() =>
  auth.role === 'viewer'
    ? 'Anda hanya memiliki akses baca (read-only).'
    : 'Tambahkan IP Pool dan NAS terlebih dahulu sebelum membuat Profile.',
)
const viewerFields = computed(() => (auth.role === 'viewer' ? [] : editFields.value))

const statusOptions = [
  { value: 'Active', label: 'Active' },
  { value: 'Disabled', label: 'Disabled' },
]

// Add: pick a pool (local address = that pool's gateway, automatically) and
// enter plain Mbps numbers instead of a raw Mikrotik rate-limit string.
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
    { key: 'price', label: 'Harga (Rp)', type: 'number', default: 0 },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    {
      key: 'remotePool',
      label: 'Remote Pool',
      type: 'select',
      default: pools.value[0]?.name ?? '',
      options: pools.value.map((p) => ({ value: p.name, label: p.name })),
    },
    { key: 'download', label: 'Download (Mbps)', type: 'number', default: 1 },
    { key: 'upload', label: 'Upload (Mbps)', type: 'number', default: 1 },
    { key: 'status', label: 'Status', type: 'select', default: 'Active', options: statusOptions },
  )
  return fields
})

// Edit: full manual precision, in case a profile needs a direct correction.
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
    { key: 'price', label: 'Harga (Rp)', type: 'number', default: 0 },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    { key: 'localAddress', label: 'Local Address', type: 'text' },
    {
      key: 'remotePool',
      label: 'Remote Pool',
      type: 'select',
      default: pools.value[0]?.name ?? '',
      options: pools.value.map((p) => ({ value: p.name, label: p.name })),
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

async function refresh() {
  loading.value = true
  error.value = null
  try {
    const promises = [list(), listPools(), listNas()]
    if (auth.role === 'superadmin') {
      promises.push(listTenants())
    }
    const [profileData, poolData, nasData, tenantData] = await Promise.all(promises)
    rows.value = profileData
    pools.value = poolData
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
    const pool = pools.value.find((p) => p.name === formModel.remotePool)
    await create({
      name: formModel.name,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
      price: Number(formModel.price),
      nasId: Number(formModel.nasId),
      localAddress: pool?.gateway ?? '',
      remotePool: formModel.remotePool,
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
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">Paket Internet</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <p v-else-if="loading" class="text-sm text-slate-400 mb-3">Loading...</p>
    <DataTable
      title="Paket Internet"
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
      <template #cell-status="{ value }">
        <Badge :variant="value === 'Active' ? 'success' : 'danger'">{{ value }}</Badge>
      </template>
    </DataTable>
  </div>
</template>
