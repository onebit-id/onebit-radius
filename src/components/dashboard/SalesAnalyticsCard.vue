<script setup>
import { RefreshCcw } from '@lucide/vue'
import SalesBarChart from './SalesBarChart.vue'

defineProps({
  stats: {
    type: Object,
    default: () => ({}),
  },
  loading: {
    type: Boolean,
    default: false,
  },
})

const emit = defineEmits(['refresh'])
</script>

<template>
  <div class="rounded-lg bg-white border border-zinc-200 p-5 flex flex-col justify-between h-full">
    <div class="flex items-start justify-between gap-2">
      <div>
        <h3 class="text-xs font-medium text-zinc-500">Capaian Pelunasan</h3>
        <p class="text-[11px] text-zinc-400 mt-0.5 tabular-nums">
          <strong class="text-emerald-600 font-semibold">{{ stats?.targetProgressPct ?? 0 }}%</strong> lunas bulan ini
        </p>
      </div>
      <button
        @click="emit('refresh')"
        class="p-1.5 rounded-md text-zinc-400 hover:bg-zinc-100 hover:text-zinc-800 transition-colors cursor-pointer"
        title="Muat Ulang Data"
      >
        <RefreshCcw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
      </button>
    </div>

    <div class="mt-3">
      <SalesBarChart :daily-sales="stats?.weeklyDailySales || []" />
    </div>
  </div>
</template>
