<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { Receipt, TrendingUp, TrendingDown, ArrowRight } from '@lucide/vue'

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

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
  }).format(val)
}

const isPositiveGrowth = computed(() => (props.stats?.weeklyEarningsGrowthPct ?? 0) >= 0)
</script>

<template>
  <div class="relative overflow-hidden rounded-lg bg-white border border-slate-200 border-t-2 border-t-[#009CDC] p-5 h-full flex flex-col justify-between">
    <div
      class="pointer-events-none absolute -top-16 -right-16 w-56 h-56 rounded-full"
      style="background: radial-gradient(circle, rgba(0, 156, 220, 0.06) 0%, transparent 70%);"
    ></div>
    <div class="relative z-10">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-medium text-slate-500">Pendapatan Minggu Ini</span>
        <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium bg-[#009CDC]/10 text-[#0077B6] dark:text-[#38BDF8]">
          <span class="w-1.5 h-1.5 rounded-full bg-[#009CDC]"></span>
          Billing Live
        </span>
      </div>

      <div class="mt-3">
        <div class="text-3xl font-semibold text-zinc-900 tracking-tight tabular-nums">
          {{ loading ? 'Memuat...' : formatRupiah(stats?.weeklyEarnings || 0) }}
        </div>
        <div class="mt-1.5 flex items-center gap-1.5 text-xs text-zinc-500">
          <component
            :is="isPositiveGrowth ? TrendingUp : TrendingDown"
            class="w-3.5 h-3.5"
            :class="isPositiveGrowth ? 'text-emerald-600' : 'text-rose-600'"
          />
          <span class="font-medium tabular-nums" :class="isPositiveGrowth ? 'text-emerald-600' : 'text-rose-600'">
            {{ Math.abs(stats?.weeklyEarningsGrowthPct || 0) }}%
          </span>
          <span>{{ isPositiveGrowth ? 'naik' : 'turun' }} dibanding minggu lalu</span>
        </div>
      </div>
    </div>

    <div class="mt-5 grid grid-cols-2 gap-4 border-t border-zinc-200 pt-4">
      <div>
        <div class="text-[11px] font-medium text-zinc-500">Total Lunas Bulan Ini</div>
        <div class="text-base font-semibold text-zinc-900 mt-0.5 tabular-nums">
          {{ loading ? '...' : formatRupiah(stats?.monthlyEarnings || 0) }}
        </div>
      </div>
      <div class="border-l border-zinc-200 pl-4">
        <div class="text-[11px] font-medium text-zinc-500">Tagihan Belum Lunas</div>
        <div class="text-base font-semibold text-amber-600 mt-0.5 tabular-nums">
          {{ loading ? '...' : formatRupiah(stats?.monthlyUnpaid || 0) }}
        </div>
      </div>
    </div>

    <div class="mt-5 pt-4 border-t border-zinc-200 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
      <button
        @click="router.push('/invoices')"
        class="inline-flex items-center justify-center gap-2 rounded-md bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)] font-medium text-xs px-3.5 py-2 transition-colors cursor-pointer"
      >
        <Receipt class="w-3.5 h-3.5" />
        <span>Buka Kasir &amp; Tagihan</span>
        <ArrowRight class="w-3.5 h-3.5" />
      </button>

      <p class="text-[11px] text-zinc-400">
        Tersinkronisasi otomatis dari riwayat pembayaran invoice.
      </p>
    </div>
  </div>
</template>
