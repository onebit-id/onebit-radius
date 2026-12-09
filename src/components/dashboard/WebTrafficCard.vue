<script setup>
import { computed } from 'vue'
import { ShieldAlert } from '@lucide/vue'

const props = defineProps({
  stats: {
    type: Object,
    default: () => ({}),
  },
  loading: {
    type: Boolean,
    default: false,
  },
})

const activePercent = computed(() => {
  const total = props.stats?.totalCustomers || 0
  if (!total) return 0
  return Math.round(((props.stats?.totalActiveCustomers || 0) / total) * 100)
})

const isolatedPercent = computed(() => {
  const total = props.stats?.totalCustomers || 0
  if (!total) return 0
  return Math.round(((props.stats?.isolatedCustomers || 0) / total) * 100)
})

const suspendedPercent = computed(() => {
  const total = props.stats?.totalCustomers || 0
  if (!total) return 0
  return Math.round(((props.stats?.suspendedCustomers || 0) / total) * 100)
})
</script>

<template>
  <div class="rounded-lg bg-white border border-zinc-200 p-5 flex flex-col justify-between h-full">
    <div class="flex items-start justify-between gap-2">
      <div>
        <h3 class="text-xs font-medium text-zinc-500">Pelanggan Terisolir</h3>
        <p class="text-[11px] text-zinc-400 mt-0.5">Status jatuh tempo &amp; suspend</p>
      </div>
      <ShieldAlert class="w-4 h-4 text-zinc-400 shrink-0" :stroke-width="1.6" />
    </div>

    <div class="mt-4">
      <div class="flex items-baseline justify-between gap-2">
        <div class="text-2xl font-semibold text-rose-600 tracking-tight tabular-nums">
          {{ loading ? '...' : (stats?.isolatedCustomers ?? 0) }}
          <span class="text-xs font-normal text-zinc-500 ml-1">pelanggan</span>
        </div>
        <span class="text-[11px] font-medium text-zinc-500 tabular-nums">
          {{ stats?.isolatedGrowthPct ?? 0 }}% dari total
        </span>
      </div>

      <!-- Segment breakdown progress bar -->
      <div class="mt-3 flex w-full h-1.5 rounded-full overflow-hidden bg-zinc-100 gap-0.5">
        <div
          class="bg-emerald-500 transition-all duration-500"
          :style="{ width: `${activePercent}%` }"
          title="Aktif Normal"
        />
        <div
          class="bg-rose-500 transition-all duration-500"
          :style="{ width: `${isolatedPercent}%` }"
          title="Terisolir"
        />
        <div
          class="bg-amber-500 transition-all duration-500"
          :style="{ width: `${suspendedPercent}%` }"
          title="Suspend / Nonaktif"
        />
      </div>

      <div class="mt-2.5 flex items-center justify-between text-[11px] text-zinc-500 tabular-nums">
        <span class="flex items-center gap-1.5">
          <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 inline-block"></span>
          Aktif {{ activePercent }}%
        </span>
        <span class="flex items-center gap-1.5">
          <span class="w-1.5 h-1.5 rounded-full bg-rose-500 inline-block"></span>
          Isolir {{ isolatedPercent }}%
        </span>
        <span class="flex items-center gap-1.5">
          <span class="w-1.5 h-1.5 rounded-full bg-amber-500 inline-block"></span>
          Suspend {{ suspendedPercent }}%
        </span>
      </div>
    </div>
  </div>
</template>
