<script setup>
import { ref, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { Building2, ChevronRight } from '@lucide/vue'
import DataTable from '../../components/ui/DataTable.vue'
import Badge from '../../components/ui/Badge.vue'
import { list, create, update, remove } from '../../api/tenants.js'

// Superadmin-only list; tenant users are redirected to their own detail page
// by the router (see router/index.js).

const columns = [
  { key: 'name', label: 'Tenant' },
  { key: 'phone', label: 'Kontak' },
  { key: 'city', label: 'Kota' },
  { key: 'status', label: 'Status' },
]

const fields = [
  { key: 'name', label: 'Tenant Name', type: 'text' },
  {
    key: 'status',
    label: 'Status',
    type: 'select',
    default: 'Active',
    options: [
      { value: 'Active', label: 'Active' },
      { value: 'Suspended', label: 'Suspended' },
    ],
  },
  {
    key: 'globalPppoePassword',
    label: 'Global PPPoE Password',
    type: 'text',
    optional: true,
    placeholder: 'contoh: 123456',
    help: 'Password default untuk akun PPPoE pelanggan jika dikosongkan.',
  },
]

const rows = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)

async function refresh() {
  loading.value = true
  error.value = null
  try {
    rows.value = await list()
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
    // Merge with the full row so the quick-edit modal doesn't wipe the
    // profile/branding fields it doesn't show.
    const row = rows.value.find((r) => r.id === id) ?? {}
    await update(id, { ...row, ...formModel })
    await refresh()
  } catch (e) {
    error.value = e.message
  } finally {
    submitting.value = false
  }
}

// Delete suspends the tenant server-side (soft delete) rather than
// hard-deleting - see backend/internal/httpapi/tenants.go.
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
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">Tenants</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <DataTable
      title="Tenants"
      :columns="columns"
      :rows="rows"
      :fields="fields"
      :submitting="submitting"
      :loading="loading"
      @add="handleAdd"
      @edit="handleEdit"
      @delete="handleDelete"
    >
      <template #cell-name="{ row }">
        <RouterLink :to="{ name: 'tenant-detail', params: { id: row.id } }" class="flex items-center gap-3 group">
          <span class="w-9 h-9 rounded-lg border border-slate-200 bg-slate-50 flex items-center justify-center overflow-hidden shrink-0">
            <img v-if="row.logo" :src="row.logo" alt="" class="max-w-full max-h-full object-contain" />
            <Building2 v-else class="w-4 h-4 text-slate-400" />
          </span>
          <span>
            <span class="block font-bold text-slate-900 group-hover:text-blue-600">{{ row.brandName || row.name }}</span>
            <span v-if="row.brandName" class="block text-xs text-slate-500">{{ row.name }}</span>
          </span>
        </RouterLink>
      </template>
      <template #cell-phone="{ row }">
        <span class="text-xs text-slate-600">
          <span class="block">{{ row.phone || '-' }}</span>
          <span v-if="row.email" class="block text-slate-400">{{ row.email }}</span>
        </span>
      </template>
      <template #cell-city="{ value }">{{ value || '-' }}</template>
      <template #cell-status="{ value }">
        <Badge :variant="value === 'Active' ? 'success' : 'danger'">{{ value }}</Badge>
      </template>
      <template #row-actions="{ row }">
        <RouterLink
          :to="{ name: 'tenant-detail', params: { id: row.id } }"
          class="p-1.5 rounded-lg text-slate-400 hover:bg-slate-100 hover:text-blue-600 transition-colors"
          title="Detail"
        >
          <ChevronRight class="w-4 h-4" />
        </RouterLink>
      </template>
    </DataTable>
  </div>
</template>
