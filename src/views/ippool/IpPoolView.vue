<script setup>
import { ref, computed, onMounted } from 'vue'
import DataTable from '../../components/ui/DataTable.vue'
import { list, create, update, remove } from '../../api/ipPools.js'
import { list as listNas } from '../../api/nas.js'
import { list as listTenants } from '../../api/tenants.js'
import { computePoolFromCidr } from '../../lib/subnet.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const nasList = ref([])
const tenants = ref([])

const columns = [
  { key: 'name', label: 'Pool Name' },
  { key: 'nasName', label: 'Target NAS' },
  { key: 'gateway', label: 'Gateway' },
  { key: 'rangeStart', label: 'Range Start' },
  { key: 'rangeEnd', label: 'Range End' },
  { key: 'total', label: 'Total IP' },
  { key: 'used', label: 'Used' },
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

// Add: pick a NAS, just a subnet, everything else is derived automatically.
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
    { key: 'name', label: 'Pool Name', type: 'text' },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    {
      key: 'subnet',
      label: 'Subnet (CIDR)',
      type: 'text',
      placeholder: 'contoh: 10.10.5.0/24',
      help: 'IP pertama otomatis jadi gateway, sisanya jadi range pool.',
    },
  )
  return fields
})

// Edit: full manual control in case a pool needs precise correction.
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
    { key: 'name', label: 'Pool Name', type: 'text' },
    {
      key: 'nasId',
      label: 'Target NAS',
      type: 'select',
      default: nasList.value[0]?.id ?? '',
      options: nasList.value.map((n) => ({ value: n.id, label: n.name })),
    },
    { key: 'gateway', label: 'Gateway', type: 'text' },
    { key: 'rangeStart', label: 'Range Start', type: 'text' },
    { key: 'rangeEnd', label: 'Range End', type: 'text' },
    { key: 'total', label: 'Total IP', type: 'number', default: 0 },
  )
  return fields
})

const canAdd = computed(() => auth.role !== 'viewer')
const blockedMessage = 'Anda hanya memiliki akses baca (read-only).'
const viewerFields = computed(() => (auth.role === 'viewer' ? [] : editFields.value))

const rows = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)

async function refresh() {
  loading.value = true
  error.value = null
  try {
    const promises = [list(), listNas()]
    if (auth.role === 'superadmin') {
      promises.push(listTenants())
    }
    const [poolData, nasData, tenantData] = await Promise.all(promises)
    rows.value = poolData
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
    const { gateway, rangeStart, rangeEnd, total } = computePoolFromCidr(formModel.subnet)
    await create({
      name: formModel.name,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
      nasId: formModel.nasId ? Number(formModel.nasId) : null,
      gateway,
      rangeStart,
      rangeEnd,
      total,
      used: 0,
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
      nasId: formModel.nasId ? Number(formModel.nasId) : null,
      total: Number(formModel.total),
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
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">IP Pool</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <p v-else-if="loading" class="text-xs text-zinc-400 mb-3">Memuat...</p>
    <DataTable
      title="IP Pools"
      :columns="computedColumns"
      :rows="rows"
      :fields="viewerFields"
      :add-fields="addFields"
      :edit-fields="editFields"
      :submitting="submitting"
      :can-add="canAdd"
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
      <template #cell-used="{ row }">
        <span
          class="inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium tabular-nums"
          :class="row.used >= row.total && row.total > 0 ? 'bg-rose-500/10 text-rose-700' : row.used > 0 ? 'bg-sky-500/10 text-sky-700' : 'bg-zinc-100 text-zinc-600'"
        >
          {{ row.used }}
        </span>
      </template>
    </DataTable>
  </div>
</template>
