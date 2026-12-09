<script setup>
import { ref, computed, watch } from 'vue'
import { Plus, X, Pencil, Trash2, Search, ArrowUpDown, ArrowUp, ArrowDown, Inbox, ChevronLeft, ChevronRight } from '@lucide/vue'
import { useConfirmStore } from '../../stores/confirm.js'
import MapPinPicker from '../map/MapPinPicker.vue'

const confirmStore = useConfirmStore()

const props = defineProps({
  title: { type: String, required: true },
  columns: { type: Array, required: true }, // [{ key, label }]
  rows: { type: Array, required: true },
  // [{ key, label, type: 'text'|'number'|'select', options?: [{value,label}], default?, optionalOnEdit?, placeholder?, help? }]
  fields: { type: Array, default: () => [] },
  addFields: { type: Array, default: null },
  editFields: { type: Array, default: null },
  submitting: { type: Boolean, default: false },
  rowKey: { type: String, default: 'id' },
  canAdd: { type: Boolean, default: true },
  blockedMessage: { type: String, default: '' },
  loading: { type: Boolean, default: false },
  searchable: { type: Boolean, default: true },
  paginated: { type: Boolean, default: true },
  defaultPageSize: { type: Number, default: 10 },
})

const emit = defineEmits(['add', 'edit', 'delete'])

const showModal = ref(false)
const mode = ref('add') // 'add' | 'edit'
const editingId = ref(null)
const formModel = ref({})

// Search, Sort, Pagination state
const searchQuery = ref('')
const sortKey = ref('')
const sortDir = ref('asc') // 'asc' | 'desc'
const currentPage = ref(1)
const pageSize = ref(props.defaultPageSize)

const activeFields = computed(() => {
  if (mode.value === 'add') return props.addFields ?? props.fields
  return props.editFields ?? props.fields
})

const hasForm = computed(() => {
  return props.fields.length > 0 || (props.addFields && props.addFields.length > 0) || (props.editFields && props.editFields.length > 0)
})

const filteredRows = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  let list = props.rows
  if (q) {
    list = list.filter((row) =>
      props.columns.some((col) => {
        const val = row[col.key]
        return val !== null && val !== undefined && String(val).toLowerCase().includes(q)
      })
    )
  }
  if (sortKey.value) {
    const key = sortKey.value
    const dir = sortDir.value === 'asc' ? 1 : -1
    list = [...list].sort((a, b) => {
      const va = a[key] ?? ''
      const vb = b[key] ?? ''
      if (typeof va === 'number' && typeof vb === 'number') return (va - vb) * dir
      return String(va).localeCompare(String(vb), undefined, { numeric: true }) * dir
    })
  }
  return list
})

const totalPages = computed(() => {
  if (!props.paginated) return 1
  return Math.max(1, Math.ceil(filteredRows.value.length / pageSize.value))
})

const displayedRows = computed(() => {
  if (!props.paginated) return filteredRows.value
  const start = (currentPage.value - 1) * pageSize.value
  return filteredRows.value.slice(start, start + pageSize.value)
})

const rangeText = computed(() => {
  const total = filteredRows.value.length
  if (total === 0) return '0 data'
  if (!props.paginated) return `${total} data`
  const start = (currentPage.value - 1) * pageSize.value + 1
  const end = Math.min(currentPage.value * pageSize.value, total)
  return `${start}–${end} dari ${total}`
})

watch([searchQuery, pageSize, () => props.rows.length], () => {
  currentPage.value = 1
})

function toggleSort(key) {
  if (sortKey.value === key) {
    if (sortDir.value === 'asc') {
      sortDir.value = 'desc'
    } else {
      sortKey.value = ''
      sortDir.value = 'asc'
    }
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

function openAddModal() {
  if (!props.canAdd) return
  mode.value = 'add'
  const initial = {}
  for (const field of props.addFields ?? props.fields) {
    if (field.type === 'map-pin') {
      initial.lat = null
      initial.lng = null
    } else {
      initial[field.key] = field.default ?? (field.type === 'number' ? 0 : '')
    }
  }
  formModel.value = initial
  editingId.value = null
  showModal.value = true
}

function openEditModal(row) {
  mode.value = 'edit'
  const initial = {}
  for (const field of props.editFields ?? props.fields) {
    if (field.type === 'map-pin') {
      initial.lat = row.lat ?? null
      initial.lng = row.lng ?? null
    } else {
      const current = row[field.key]
      initial[field.key] = current ?? field.default ?? (field.type === 'number' ? 0 : '')
    }
  }
  formModel.value = initial
  editingId.value = row[props.rowKey]
  showModal.value = true
}

function closeModal() {
  showModal.value = false
}

function handleSubmit() {
  if (mode.value === 'add') {
    emit('add', { ...formModel.value })
  } else {
    emit('edit', editingId.value, { ...formModel.value })
  }
  showModal.value = false
}

async function handleDelete(row) {
  const ok = await confirmStore.ask({
    title: `Hapus ${props.title}`,
    message: `Apakah Anda yakin ingin menghapus data ${props.title.toLowerCase()} ini? Tindakan ini tidak dapat dibatalkan.`,
    confirmText: 'Hapus',
    cancelText: 'Batal',
    variant: 'danger',
  })
  if (ok) {
    emit('delete', row[props.rowKey])
  }
}
</script>

<template>
  <div class="bg-white rounded-lg border border-zinc-200 overflow-hidden">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between px-4 py-3 border-b border-zinc-200 gap-3 bg-white">
      <div class="flex items-center gap-2">
        <h2 class="text-sm font-semibold text-zinc-900">{{ title }}</h2>
        <span
          v-if="!loading"
          class="text-[11px] font-medium px-2 py-0.5 rounded-full bg-zinc-100 text-zinc-600 tabular-nums"
        >
          {{ rows.length }}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-2 w-full sm:w-auto justify-end">
        <!-- Search Box -->
        <div v-if="searchable" class="relative flex-1 sm:flex-initial sm:w-56">
          <Search class="w-3.5 h-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari data..."
            class="w-full h-8 bg-zinc-50 border border-zinc-200 rounded-md pl-8 pr-7 text-xs text-zinc-800 placeholder:text-zinc-400 outline-none focus:bg-white focus:border-[var(--color-onebit-primary)] transition-colors"
          />
          <button
            v-if="searchQuery"
            type="button"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-zinc-400 hover:text-zinc-600"
            @click="searchQuery = ''"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <slot name="header-actions"></slot>

        <p v-if="!loading && !canAdd && blockedMessage" class="text-xs text-amber-600 font-medium text-right">
          {{ blockedMessage }}
        </p>
        <button
          v-else-if="!loading && hasForm"
          class="inline-flex items-center gap-1.5 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] disabled:opacity-50 disabled:cursor-not-allowed text-[var(--btn-primary-text)] text-xs font-medium px-3 h-8 transition-colors shrink-0 cursor-pointer"
          :disabled="!canAdd"
          @click="openAddModal"
        >
          <Plus class="w-3.5 h-3.5" />
          Tambah
        </button>
      </div>
    </div>

    <!-- Table -->
    <div class="overflow-x-auto">
      <table class="w-full text-[13px]">
        <thead>
          <tr class="text-left text-zinc-500 bg-zinc-50 border-b border-zinc-200 text-xs font-medium">
            <th
              v-for="col in columns"
              :key="col.key"
              class="px-4 py-2.5 font-medium whitespace-nowrap select-none cursor-pointer hover:text-zinc-900 transition-colors"
              @click="toggleSort(col.key)"
            >
              <span class="inline-flex items-center gap-1">
                {{ col.label }}
                <ArrowUp v-if="sortKey === col.key && sortDir === 'asc'" class="w-3 h-3 text-zinc-900" />
                <ArrowDown v-else-if="sortKey === col.key && sortDir === 'desc'" class="w-3 h-3 text-zinc-900" />
                <ArrowUpDown v-else class="w-3 h-3 opacity-35" />
              </span>
            </th>
            <th v-if="hasForm || $slots['row-actions']" class="px-4 py-2.5 font-medium whitespace-nowrap text-right">Aksi</th>
          </tr>
        </thead>

        <!-- Skeleton Loading -->
        <tbody v-if="loading">
          <tr v-for="n in 5" :key="n" class="border-b border-zinc-100 last:border-0">
            <td v-for="col in columns" :key="col.key" class="px-4 py-3">
              <div class="h-3.5 bg-zinc-200/70 rounded animate-pulse w-3/4"></div>
            </td>
            <td v-if="hasForm || $slots['row-actions']" class="px-4 py-3 text-right">
              <div class="h-3.5 bg-zinc-200/70 rounded animate-pulse w-12 ml-auto"></div>
            </td>
          </tr>
        </tbody>

        <!-- Empty State -->
        <tbody v-else-if="displayedRows.length === 0">
          <tr>
            <td :colspan="columns.length + (hasForm || $slots['row-actions'] ? 1 : 0)" class="px-4 py-10 text-center">
              <div class="flex flex-col items-center justify-center gap-1.5 text-zinc-400">
                <Inbox class="w-7 h-7 stroke-[1.5]" />
                <p class="text-xs font-medium text-zinc-600">
                  {{ searchQuery ? `Tidak ada hasil untuk "${searchQuery}"` : 'Belum ada data tersedia' }}
                </p>
                <button
                  v-if="searchQuery"
                  type="button"
                  class="text-xs font-medium text-[var(--color-onebit-primary)] hover:underline mt-0.5"
                  @click="searchQuery = ''"
                >
                  Reset pencarian
                </button>
              </div>
            </td>
          </tr>
        </tbody>

        <!-- Data Rows -->
        <tbody v-else class="divide-y divide-zinc-100">
          <tr
            v-for="(row, i) in displayedRows"
            :key="row[rowKey] ?? i"
            class="hover:bg-zinc-50 transition-colors"
          >
            <td v-for="col in columns" :key="col.key" class="px-4 py-2.5 text-zinc-700 whitespace-nowrap">
              <slot :name="`cell-${col.key}`" :row="row" :value="row[col.key]">
                {{ row[col.key] }}
              </slot>
            </td>
            <td v-if="hasForm || $slots['row-actions']" class="px-4 py-2.5 whitespace-nowrap text-right">
              <div class="flex justify-end gap-1">
                <slot name="row-actions" :row="row"></slot>
                <button
                  v-if="hasForm"
                  class="p-1.5 rounded-md text-zinc-400 hover:bg-zinc-100 hover:text-zinc-900 transition-colors"
                  title="Edit"
                  @click="openEditModal(row)"
                >
                  <Pencil class="w-3.5 h-3.5" />
                </button>
                <button
                  v-if="hasForm"
                  class="p-1.5 rounded-md text-zinc-400 hover:bg-rose-50 hover:text-rose-600 transition-colors"
                  title="Hapus"
                  @click="handleDelete(row)"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination Footer -->
    <div
      v-if="paginated && !loading && filteredRows.length > 0"
      class="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 border-t border-slate-200 dark:border-slate-400/[0.12] bg-slate-50/70 dark:bg-[#0F1520] text-xs text-slate-500 dark:text-slate-400"
    >
      <div class="flex items-center gap-2">
        <span>Tampilkan</span>
        <select
          v-model.number="pageSize"
          class="bg-white dark:bg-[#161E2E] border border-slate-200 dark:border-slate-400/[0.18] rounded-md px-2 py-1 text-xs font-medium text-slate-700 dark:text-slate-200 outline-none focus:border-[#009CDC]"
        >
          <option :value="10">10</option>
          <option :value="25">25</option>
          <option :value="50">50</option>
          <option :value="100">100</option>
        </select>
        <span class="tabular-nums">• {{ rangeText }}</span>
      </div>

      <div class="flex items-center gap-1.5">
        <button
          type="button"
          :disabled="currentPage <= 1"
          class="p-1.5 rounded-md border border-slate-200 dark:border-slate-400/[0.18] bg-white dark:bg-[#161E2E] text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-[#1E293B] disabled:opacity-40 disabled:cursor-not-allowed transition-colors cursor-pointer"
          @click="currentPage--"
        >
          <ChevronLeft class="w-3.5 h-3.5" />
        </button>
        <span class="px-2 font-medium text-slate-700 dark:text-slate-200 tabular-nums">
          {{ currentPage }} / {{ totalPages }}
        </span>
        <button
          type="button"
          :disabled="currentPage >= totalPages"
          class="p-1.5 rounded-md border border-slate-200 dark:border-slate-400/[0.18] bg-white dark:bg-[#161E2E] text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-[#1E293B] disabled:opacity-40 disabled:cursor-not-allowed transition-colors cursor-pointer"
          @click="currentPage++"
        >
          <ChevronRight class="w-3.5 h-3.5" />
        </button>
      </div>
    </div>

    <!-- Add/Edit Modal -->
    <div
      v-if="showModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 backdrop-blur-xs px-4"
      @click.self="closeModal"
    >
      <div
        class="w-full rounded-lg bg-white border border-zinc-200 shadow-xl p-5 max-h-[90vh] overflow-y-auto"
        :class="activeFields.some((f) => f.type === 'map-pin') ? 'max-w-xl' : 'max-w-md'"
      >
        <div class="flex items-center justify-between mb-4 pb-3 border-b border-zinc-100">
          <h3 class="text-sm font-semibold text-zinc-900">
            {{ mode === 'add' ? 'Tambah' : 'Edit' }} {{ title }}
          </h3>
          <button class="p-1 rounded-md text-zinc-400 hover:text-zinc-700 hover:bg-zinc-100 transition-colors" @click="closeModal">
            <X class="w-4 h-4" />
          </button>
        </div>

        <form class="space-y-3" @submit.prevent="handleSubmit">
          <div v-for="field in activeFields" :key="field.key">
            <label class="block text-xs font-medium text-zinc-700 mb-1">
              {{ field.label }}
              <span v-if="mode === 'edit' && field.optionalOnEdit" class="text-zinc-400 font-normal">
                (kosongkan jika tidak diubah)
              </span>
            </label>
            <select
              v-if="field.type === 'select'"
              v-model="formModel[field.key]"
              :required="!field.optional"
              class="w-full bg-white border border-zinc-200 rounded-md px-3 py-1.5 text-sm text-zinc-900 outline-none focus:border-[var(--color-onebit-primary)] transition-colors"
            >
              <option v-for="opt in field.options" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
            <MapPinPicker
              v-else-if="field.type === 'map-pin'"
              :lat="typeof formModel.lat === 'number' ? formModel.lat : null"
              :lng="typeof formModel.lng === 'number' ? formModel.lng : null"
              @update:lat="formModel.lat = $event"
              @update:lng="formModel.lng = $event"
              :pin-label="field.pinLabel || 'Lokasi'"
              :reference-points="field.referencePoints || []"
              height="200px"
            />
            <input
              v-else
              v-model="formModel[field.key]"
              :type="field.type === 'number' ? 'number' : 'text'"
              :step="field.type === 'number' ? 'any' : undefined"
              :placeholder="field.placeholder"
              :required="!field.optional && !(mode === 'edit' && field.optionalOnEdit)"
              class="w-full bg-white border border-zinc-200 rounded-md px-3 py-1.5 text-sm text-zinc-900 placeholder:text-zinc-400 outline-none focus:border-[var(--color-onebit-primary)] transition-colors"
            />
            <p v-if="field.help" class="mt-1 text-[11px] text-zinc-500">{{ field.help }}</p>
          </div>

          <div class="flex justify-end gap-2 pt-3 border-t border-zinc-100">
            <button
              type="button"
              class="rounded-md px-3 py-1.5 text-xs font-medium text-zinc-600 hover:bg-zinc-100 border border-zinc-200 transition-colors"
              @click="closeModal"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] disabled:opacity-50 text-[var(--btn-primary-text)] text-xs font-semibold px-4 py-1.5 transition-colors cursor-pointer"
            >
              Simpan
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
