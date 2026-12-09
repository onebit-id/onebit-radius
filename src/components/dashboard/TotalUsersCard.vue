<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { TrendingUp, TrendingDown, Users } from '@lucide/vue'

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

const router = useRouter()
const isPositiveGrowth = computed(() => (props.stats?.newCustomersGrowthPct ?? 0) >= 0)
</script>

<template>
  <div class="rounded-lg bg-white border border-zinc-200 p-5 flex flex-col justify-between h-full">
    <div class="flex items-start justify-between gap-2">
      <div>
        <h3 class="text-xs font-medium text-zinc-500">Penambahan Pelanggan</h3>
        <p class="text-[11px] text-zinc-400 mt-0.5">Aktivasi baru bulan ini</p>
      </div>
      <Users class="w-4 h-4 text-zinc-400 shrink-0" :stroke-width="1.6" />
    </div>

    <div class="mt-4 flex items-end justify-between gap-2">
      <div>
        <div class="text-2xl font-semibold text-zinc-900 tracking-tight tabular-nums">
          {{ loading ? '...' : (stats?.newCustomersThisMonth ?? 0) }}
        </div>
        <p class="text-xs text-zinc-500 mt-1.5 flex items-center gap-1 tabular-nums">
          <component
            :is="isPositiveGrowth ? TrendingUp : TrendingDown"
            class="w-3.5 h-3.5"
            :class="isPositiveGrowth ? 'text-emerald-600' : 'text-rose-600'"
          />
          <span class="font-medium" :class="isPositiveGrowth ? 'text-emerald-600' : 'text-rose-600'">
            {{ isPositiveGrowth ? '+' : '' }}{{ stats?.newCustomersGrowthPct ?? 0 }}%
          </span>
          <span>dari bulan lalu</span>
        </p>
      </div>

      <button
        @click="router.push('/pppoe-user')"
        class="text-xs text-[#0077B6] dark:text-[#009CDC] hover:underline font-medium cursor-pointer"
      >
        Lihat Pelanggan &rarr;
      </button>
    </div>
  </div>
</template>
