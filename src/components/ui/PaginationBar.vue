<script setup>
import { computed } from 'vue'
import { ChevronLeft, ChevronRight } from '@lucide/vue'

const props = defineProps({
  currentPage: { type: Number, required: true },
  pageSize: { type: Number, required: true },
  totalItems: { type: Number, required: true },
  totalPages: { type: Number, required: true },
})

defineEmits(['update:currentPage', 'update:pageSize'])

const rangeText = computed(() => {
  if (props.totalItems === 0) return '0 data'
  const start = (props.currentPage - 1) * props.pageSize + 1
  const end = Math.min(props.currentPage * props.pageSize, props.totalItems)
  return `${start}–${end} dari ${props.totalItems}`
})
</script>

<template>
  <div
    v-if="totalItems > 0"
    class="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 border-t border-slate-200 dark:border-slate-400/[0.12] bg-slate-50/70 dark:bg-[#0F1520] text-xs text-slate-500 dark:text-slate-400"
  >
    <div class="flex items-center gap-2">
      <span>Tampilkan</span>
      <select
        :value="pageSize"
        class="bg-white dark:bg-[#161E2E] border border-slate-200 dark:border-slate-400/[0.18] rounded-md px-2 py-1 text-xs font-medium text-slate-700 dark:text-slate-200 outline-none focus:border-[#009CDC]"
        @change="$emit('update:pageSize', Number($event.target.value)); $emit('update:currentPage', 1)"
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
        @click="$emit('update:currentPage', currentPage - 1)"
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
        @click="$emit('update:currentPage', currentPage + 1)"
      >
        <ChevronRight class="w-3.5 h-3.5" />
      </button>
    </div>
  </div>
</template>
