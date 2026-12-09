<script setup>
import { ref, computed, onMounted } from 'vue'
import { Wrench, X } from '@lucide/vue'
import DataTable from '../../components/ui/DataTable.vue'
import Badge from '../../components/ui/Badge.vue'
import { list, create, update, remove, configurePPPoE } from '../../api/nas.js'
import { list as listTenants } from '../../api/tenants.js'
import { validateExactHostIp } from '../../lib/subnet.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const columns = [
  { key: 'name', label: 'NAS Name' },
  { key: 'ipAddress', label: 'IP Address' },
  { key: 'type', label: 'Type' },
  { key: 'secret', label: 'Secret' },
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

const tenants = ref([])

const fields = computed(() => {
  if (auth.role === 'viewer') return []
  const list = []
  if (auth.role === 'superadmin') {
    list.push({
      key: 'tenantId',
      label: 'Tenant',
      type: 'select',
      default: tenants.value[0]?.id ?? '',
      options: tenants.value.map((t) => ({ value: t.id, label: t.name })),
    })
  }
  list.push(
    { key: 'name', label: 'NAS Name', type: 'text' },
    {
      key: 'ipAddress',
      label: 'IP Address',
      type: 'text',
      placeholder: 'contoh: 192.168.88.1',
      help: 'Harus IP exact router (bukan network/CIDR, tidak boleh 0.0.0.0/0).',
    },
    { key: 'type', label: 'Type', type: 'text', default: 'Mikrotik' },
    { key: 'secret', label: 'Secret', type: 'text' },
    { key: 'apiUsername', label: 'API Username', type: 'text', placeholder: 'Admin', optional: true },
    { key: 'apiPassword', label: 'API Password', type: 'text', placeholder: '***', optional: true, optionalOnEdit: true },
    { key: 'apiPort', label: 'API Port', type: 'number', default: 8728, help: 'Default is 8728' },
    {
      key: 'status',
      label: 'Status',
      type: 'select',
      default: 'Online',
      options: [
        { value: 'Online', label: 'Online' },
        { value: 'Offline', label: 'Offline' },
      ],
    },
  )
  return list
})

const canAdd = computed(() => auth.role !== 'viewer')
const blockedMessage = 'Anda hanya memiliki akses baca (read-only).'

const rows = ref([])
const loading = ref(true)
const error = ref(null)
const submitting = ref(false)
const configuringNasId = ref(null)
const configureForm = ref({ radiusIp: window.location.hostname, interface: 'ether2' })

function openConfigureModal(row) {
  configuringNasId.value = row.id
}

function closeConfigureModal() {
  configuringNasId.value = null
}

async function handleConfigurePPPoE() {
  submitting.value = true
  error.value = null
  try {
    await configurePPPoE(configuringNasId.value, { ...configureForm.value })
    closeConfigureModal()
    alert('Router successfully configured for PPPoE!')
  } catch (e) {
    error.value = 'Configuration failed: ' + e.message
  } finally {
    submitting.value = false
  }
}

async function refresh() {
  loading.value = true
  error.value = null
  try {
    const promises = [list()]
    if (auth.role === 'superadmin') {
      promises.push(listTenants())
    }
    const [nasData, tenantData] = await Promise.all(promises)
    rows.value = nasData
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
    const ipAddress = validateExactHostIp(formModel.ipAddress)
    await create({
      ...formModel,
      ipAddress,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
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
  error.value = null
  try {
    const ipAddress = validateExactHostIp(formModel.ipAddress)
    await update(id, {
      ...formModel,
      ipAddress,
      tenantId: formModel.tenantId ? Number(formModel.tenantId) : undefined,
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
    <h1 class="text-xl font-semibold text-zinc-900 tracking-tight mb-4">Router NAS</h1>
    <p v-if="error" class="text-xs text-rose-600 mb-3">{{ error }}</p>
    <p v-else-if="loading" class="text-xs text-zinc-500 mb-3">Memuat...</p>
    <DataTable
      title="NAS Devices"
      :columns="computedColumns"
      :rows="rows"
      :fields="fields"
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
      <template #cell-ipAddress="{ value }">
        <span class="font-mono text-xs text-zinc-700">{{ value }}</span>
      </template>
      <template #cell-secret>
        <span class="tracking-widest">••••••••</span>
      </template>
      <template #cell-status="{ value }">
        <Badge :variant="value === 'Online' ? 'success' : 'danger'">{{ value }}</Badge>
      </template>
      <template #row-actions="{ row }">
        <button
          v-if="canAdd"
          class="p-1.5 rounded-lg text-slate-500 hover:bg-blue-600 hover:text-white"
          title="Auto Configure PPPoE"
          @click="openConfigureModal(row)"
        >
          <Wrench class="w-4 h-4" />
        </button>
      </template>
    </DataTable>

    <!-- Configure Modal -->
    <div
      v-if="configuringNasId"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 backdrop-blur-sm px-4"
      @click.self="closeConfigureModal"
    >
      <div class="w-full max-w-md rounded-lg bg-white border border-zinc-200 p-5 shadow-xl space-y-4">
        <div class="flex items-center justify-between pb-3 border-b border-slate-200">
          <h3 class="text-base font-semibold text-slate-900">Auto Configure Router (Mikrotik)</h3>
          <button class="text-slate-400 hover:text-slate-600" @click="closeConfigureModal">
            <X class="w-4 h-4" />
          </button>
        </div>
        <p class="text-xs text-slate-500">
          Tindakan ini akan mengaktifkan RADIUS Client, mengaktifkan opsi Use Radius pada PPP, dan membuat PPPoE Server di interface yang Anda tentukan.
        </p>

        <form class="space-y-4" @submit.prevent="handleConfigurePPPoE">
          <div>
            <label class="block text-xs font-medium text-slate-700 mb-1">Radius IP</label>
            <input
              v-model="configureForm.radiusIp"
              type="text"
              required
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 outline-none focus:ring-2 focus:ring-blue-600/30 focus:border-blue-500"
              placeholder="192.168.x.x"
            />
            <p class="mt-1 text-xs text-slate-400">IP address goradius agar Mikrotik bisa menghubungi server ini.</p>
          </div>
          <div>
            <label class="block text-xs font-medium text-slate-700 mb-1">Mikrotik Interface</label>
            <input
              v-model="configureForm.interface"
              type="text"
              required
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 outline-none focus:ring-2 focus:ring-blue-600/30 focus:border-blue-500"
              placeholder="ether2"
            />
            <p class="mt-1 text-xs text-slate-400">Interface tempat PPPoE Server akan disiarkan (contoh: ether2, bridge1).</p>
          </div>

          <div class="flex justify-end gap-2 pt-3 border-t border-slate-200">
            <button
              type="button"
              class="rounded-lg px-3.5 py-2 text-sm font-medium text-slate-700 bg-slate-100 hover:bg-slate-200 transition-colors"
              @click="closeConfigureModal"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-white text-sm font-semibold px-4 py-2 transition-colors"
            >
              Configure Now
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
