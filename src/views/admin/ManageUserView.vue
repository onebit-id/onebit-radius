<script setup>
import { ref, computed, onMounted } from 'vue'
import DataTable from '../../components/ui/DataTable.vue'
import Badge from '../../components/ui/Badge.vue'
import { list, create, update, remove } from '../../api/adminUsers.js'
import { list as listTenants } from '../../api/tenants.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const columns = [
  { key: 'username', label: 'Username' },
  { key: 'email', label: 'Email' },
  { key: 'role', label: 'Role' },
  { key: 'enabled', label: 'Enabled' },
]

const roleOptions = computed(() => {
  if (auth.role === 'superadmin') {
    return [
      { value: 'superadmin', label: 'Superadmin' },
      { value: 'tenant_admin', label: 'Tenant Admin' },
      { value: 'operator', label: 'Operator' },
      { value: 'viewer', label: 'Viewer' },
    ]
  }
  return [
    { value: 'tenant_admin', label: 'Tenant Admin' },
    { value: 'operator', label: 'Operator' },
    { value: 'viewer', label: 'Viewer' },
  ]
})

const tenants = ref([])

const fields = computed(() => {
  const base = [
    { key: 'username', label: 'Username', type: 'text' },
    { key: 'email', label: 'Email', type: 'text' },
    { key: 'password', label: 'Password', type: 'text', optionalOnEdit: true },
    { key: 'role', label: 'Role', type: 'select', options: roleOptions.value, default: roleOptions.value[0]?.value },
  ]
  if (auth.role === 'superadmin') {
    base.push({
      key: 'tenantId',
      label: 'Tenant',
      type: 'select',
      optional: true,
      help: 'Leave unset only when Role is Superadmin',
      options: tenants.value.map((t) => ({ value: t.id, label: t.name })),
    })
  }
  return base
})

const rows = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)

async function refresh() {
  loading.value = true
  error.value = null
  try {
    const tasks = [list()]
    if (auth.role === 'superadmin') tasks.push(listTenants())
    const [users, tenantList] = await Promise.all(tasks)
    rows.value = users
    if (tenantList) tenants.value = tenantList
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
    await create(formModel)
    await refresh()
  } catch (e) {
    error.value = e.message
  } finally {
    submitting.value = false
  }
}

async function handleEdit(id, formModel) {
  submitting.value = true
  error.value = null
  try {
    await update(id, formModel)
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

function tenantName(id) {
  return tenants.value.find((t) => t.id === id)?.name ?? '—'
}

onMounted(refresh)
</script>

<template>
  <div>
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">Manajemen User</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <p v-else-if="loading" class="text-xs text-zinc-400 mb-3">Memuat...</p>
    <DataTable
      title="Admin Users"
      :columns="auth.role === 'superadmin' ? [{ key: 'tenant', label: 'Tenant' }, ...columns] : columns"
      :rows="rows"
      :fields="fields"
      :submitting="submitting"
      @add="handleAdd"
      @edit="handleEdit"
      @delete="handleDelete"
    >
      <template #cell-role="{ value }">
        <Badge variant="neutral">{{ value }}</Badge>
      </template>
      <template #cell-enabled="{ value }">
        <Badge :variant="value ? 'success' : 'danger'">{{ value ? 'Enabled' : 'Disabled' }}</Badge>
      </template>
      <template #cell-tenant="{ row }">
        <span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-zinc-100 text-zinc-700 border border-zinc-200">
          {{ row.tenantName || (row.tenantId ? tenantName(row.tenantId) : 'Semua Tenant') }}
        </span>
      </template>
    </DataTable>
  </div>
</template>
