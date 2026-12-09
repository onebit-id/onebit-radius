<script setup>
import { ref } from 'vue'
import {
  LayoutDashboard,
  Users,
  Receipt,
  Ticket,
  Radio,
  Router,
  CreditCard,
  Building2,
  TrendingUp,
  Wifi,
  WifiOff,
  Server,
  Lock,
} from '@lucide/vue'

defineProps({
  isDark: {
    type: Boolean,
    default: true,
  },
})

const activeNav = ref('Dashboard')

const sidebarItems = [
  { name: 'Dashboard', icon: LayoutDashboard },
  { name: 'Data Pelanggan', icon: Users },
  { name: 'Tagihan & Invoice', icon: Receipt },
  { name: 'Voucher Hotspot', icon: Ticket },
  { name: 'Sesi & Log RADIUS', icon: Radio },
  { name: 'Router NAS', icon: Router },
  { name: 'Payment Gateway', icon: CreditCard },
  { name: 'Tenants', icon: Building2 },
]

const chartDays = [
  { day: 'Sen', paid: 72, total: 88, label: 'Rp 2.450.000' },
  { day: 'Sel', paid: 64, total: 78, label: 'Rp 2.180.000' },
  { day: 'Rab', paid: 86, total: 96, label: 'Rp 3.120.000' },
  { day: 'Kam', paid: 78, total: 90, label: 'Rp 2.760.000' },
  { day: 'Jum', paid: 92, total: 100, label: 'Rp 3.480.000' },
  { day: 'Sab', paid: 68, total: 82, label: 'Rp 2.340.000' },
  { day: 'Min', paid: 62, total: 75, label: 'Rp 2.120.000' },
]

const hoveredBar = ref(null)
</script>

<template>
  <div
    class="relative mx-auto w-full max-w-6xl overflow-hidden rounded-xl border transition-colors"
    :class="
      isDark
        ? 'border-slate-400/[0.14] bg-[#0F1520] shadow-2xl'
        : 'border-slate-200 bg-white shadow-xl shadow-slate-900/[0.06]'
    "
  >
    <!-- Window Top Bar -->
    <div
      class="flex items-center justify-between border-b px-4 py-2.5"
      :class="
        isDark
          ? 'border-slate-400/[0.12] bg-[#0C111B]'
          : 'border-slate-200 bg-[#F1F5F9]'
      "
    >
      <div class="flex items-center gap-1.5">
        <span class="h-2.5 w-2.5 rounded-full bg-slate-400/40" />
        <span class="h-2.5 w-2.5 rounded-full bg-slate-400/40" />
        <span class="h-2.5 w-2.5 rounded-full bg-slate-400/40" />
      </div>

      <div
        class="flex items-center gap-2 rounded-md border px-3 py-1 text-xs font-mono"
        :class="
          isDark
            ? 'border-slate-400/[0.14] bg-[#090D14] text-slate-400'
            : 'border-slate-200 bg-white text-slate-500'
        "
      >
        <Lock class="h-3 w-3 text-emerald-500" :stroke-width="1.6" />
        <span class="truncate">radius.onebit.id</span>
      </div>

      <div class="hidden items-center gap-1.5 sm:flex">
        <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" />
        <span class="text-[11px] font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
          RADIUS Live
        </span>
      </div>
    </div>

    <!-- App Body -->
    <div class="grid grid-cols-1 lg:grid-cols-[220px_1fr]">
      <!-- Sidebar -->
      <aside
        class="hidden border-r p-3 lg:flex lg:flex-col lg:justify-between"
        :class="
          isDark
            ? 'border-slate-400/[0.12] bg-[#0C111B]'
            : 'border-slate-200 bg-[#F1F5F9]'
        "
      >
        <div>
          <div class="mb-4 flex items-center gap-2 px-2 py-1">
            <img
              :src="isDark ? '/onebit-logo-white.png' : '/onebit-logo-dark.png'"
              alt="Onebit"
              class="h-5 w-auto object-contain"
            />
            <span
              class="rounded-full px-1.5 py-0.5 text-[10px] font-medium border"
              :class="
                isDark
                  ? 'bg-[#009CDC]/15 text-[#38BDF8] border-[#009CDC]/25'
                  : 'bg-[#009CDC]/10 text-[#0060B6] border-[#009CDC]/20'
              "
            >
              RADIUS
            </span>
          </div>

          <nav class="space-y-0.5">
            <button
              v-for="item in sidebarItems"
              :key="item.name"
              type="button"
              @click="activeNav = item.name"
              class="flex w-full items-center gap-2.5 rounded-md border-l-2 px-2.5 py-1.5 text-left text-xs transition-colors cursor-pointer"
              :class="
                activeNav === item.name
                  ? isDark
                    ? 'border-[#009CDC] bg-[#009CDC]/10 text-[#009CDC] font-medium'
                    : 'border-[#009CDC] bg-[#009CDC]/10 text-[#0060B6] font-medium'
                  : isDark
                    ? 'border-transparent text-slate-400 hover:bg-white/[0.04] hover:text-slate-200'
                    : 'border-transparent text-slate-600 hover:bg-black/[0.04] hover:text-slate-900'
              "
            >
              <component :is="item.icon" class="h-3.5 w-3.5 shrink-0" :stroke-width="1.6" />
              <span class="truncate">{{ item.name }}</span>
            </button>
          </nav>
        </div>

        <div
          class="mt-4 rounded-lg border p-2.5 text-[11px]"
          :class="
            isDark
              ? 'border-slate-400/[0.12] bg-[#0F1520] text-slate-400'
              : 'border-slate-200 bg-white text-slate-600'
          "
        >
          <div class="flex items-center justify-between font-medium">
            <span :class="isDark ? 'text-slate-200' : 'text-slate-800'">RouterOS API</span>
            <span class="text-emerald-500 font-mono">4/4 Up</span>
          </div>
          <p class="mt-0.5 text-[10px] opacity-80">CoA &amp; Auto-Isolir aktif</p>
        </div>
      </aside>

      <!-- Main Dashboard Content -->
      <div
        class="p-4 sm:p-5 lg:p-6"
        :class="isDark ? 'bg-[#090D14]' : 'bg-[#F8FAFC]'"
      >
        <!-- Top Asymmetric Row -->
        <div class="grid grid-cols-1 gap-3.5 lg:grid-cols-12">
          <!-- Left: Revenue Summary Card (matching EarningCard) -->
          <div
            class="relative overflow-hidden rounded-lg border border-t-2 border-t-[#009CDC] p-5 lg:col-span-7 flex flex-col justify-between"
            :class="
              isDark
                ? 'border-slate-400/[0.12] bg-[#0F1520]'
                : 'border-slate-200 bg-white'
            "
          >
            <div>
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
                  Pendapatan Minggu Ini
                </span>
                <span
                  class="inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-medium"
                  :class="isDark ? 'bg-[#009CDC]/15 text-[#38BDF8]' : 'bg-[#009CDC]/10 text-[#0060B6]'"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-[#009CDC]" />
                  Billing Live
                </span>
              </div>

              <div class="mt-3 flex flex-wrap items-baseline gap-3">
                <div
                  class="text-2xl font-semibold tracking-tight tabular-nums sm:text-3xl"
                  :class="isDark ? 'text-slate-50' : 'text-slate-900'"
                >
                  Rp 18.450.000
                </div>
                <span class="inline-flex items-center gap-1 text-xs font-medium text-emerald-500 tabular-nums">
                  <TrendingUp class="h-3.5 w-3.5" :stroke-width="1.6" />
                  +14% vs minggu lalu
                </span>
              </div>
            </div>

            <div
              class="mt-4 grid grid-cols-2 gap-4 border-t pt-3.5"
              :class="isDark ? 'border-slate-400/[0.12]' : 'border-slate-200'"
            >
              <div>
                <p class="text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Total Lunas Bulan Ini</p>
                <p class="mt-0.5 text-sm font-semibold tabular-nums" :class="isDark ? 'text-slate-100' : 'text-slate-900'">
                  Rp 64.820.000
                </p>
              </div>
              <div class="border-l pl-4" :class="isDark ? 'border-slate-400/[0.12]' : 'border-slate-200'">
                <p class="text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Tagihan Belum Lunas</p>
                <p class="mt-0.5 text-sm font-semibold text-amber-500 tabular-nums">Rp 4.190.000</p>
              </div>
            </div>

            <div
              class="mt-4 flex flex-wrap items-center justify-between gap-2 border-t pt-3.5"
              :class="isDark ? 'border-slate-400/[0.12]' : 'border-slate-200'"
            >
              <span class="text-[11px]" :class="isDark ? 'text-slate-500' : 'text-slate-400'">
                Auto-settlement Xendit, Midtrans, Tripay &amp; Duitku
              </span>
              <a
                href="#harga"
                class="inline-flex items-center gap-1.5 rounded-md bg-[#009CDC] px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-[#0088BE]"
              >
                Buka Kasir &amp; Tagihan
              </a>
            </div>
          </div>

          <!-- Right: 2x2 KPI Grid -->
          <div class="grid grid-cols-2 gap-3 lg:col-span-5">
            <div
              class="rounded-lg border p-3.5 flex flex-col justify-between"
              :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
            >
              <div class="flex items-center justify-between">
                <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Total Pelanggan</span>
                <Users class="h-3.5 w-3.5 text-slate-400" :stroke-width="1.6" />
              </div>
              <div class="my-2 text-2xl font-semibold tabular-nums" :class="isDark ? 'text-slate-50' : 'text-slate-900'">491</div>
              <div class="flex items-center gap-1.5 text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
                <span class="h-1.5 w-1.5 rounded-full bg-slate-400" />Terdaftar
              </div>
            </div>

            <div
              class="rounded-lg border p-3.5 flex flex-col justify-between"
              :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
            >
              <div class="flex items-center justify-between">
                <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Online Live</span>
                <Wifi class="h-3.5 w-3.5 text-slate-400" :stroke-width="1.6" />
              </div>
              <div class="my-2 text-2xl font-semibold tabular-nums" :class="isDark ? 'text-slate-50' : 'text-slate-900'">472</div>
              <div class="flex items-center gap-1.5 text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
                <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" />96% aktif
              </div>
            </div>

            <div
              class="rounded-lg border p-3.5 flex flex-col justify-between"
              :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
            >
              <div class="flex items-center justify-between">
                <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Offline</span>
                <WifiOff class="h-3.5 w-3.5 text-slate-400" :stroke-width="1.6" />
              </div>
              <div class="my-2 text-2xl font-semibold tabular-nums" :class="isDark ? 'text-slate-50' : 'text-slate-900'">19</div>
              <div class="flex items-center gap-1.5 text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
                <span class="h-1.5 w-1.5 rounded-full bg-rose-500" />4% offline
              </div>
            </div>

            <div
              class="rounded-lg border p-3.5 flex flex-col justify-between"
              :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
            >
              <div class="flex items-center justify-between">
                <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Total NAS</span>
                <Server class="h-3.5 w-3.5 text-slate-400" :stroke-width="1.6" />
              </div>
              <div class="my-2 text-2xl font-semibold tabular-nums" :class="isDark ? 'text-slate-50' : 'text-slate-900'">4</div>
              <div class="flex items-center gap-1.5 text-[11px]" :class="isDark ? 'text-slate-400' : 'text-slate-500'">
                <span class="h-1.5 w-1.5 rounded-full bg-slate-400" />Router MikroTik
              </div>
            </div>
          </div>
        </div>

        <!-- Bottom Row -->
        <div class="mt-3.5 grid grid-cols-1 gap-3.5 md:grid-cols-3">
          <div
            class="rounded-lg border p-4"
            :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
          >
            <div class="flex items-center justify-between">
              <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Penambahan Pelanggan</span>
              <span class="text-[11px] font-medium text-emerald-500 tabular-nums">+28 bln ini</span>
            </div>
            <div class="mt-3 space-y-2 text-xs">
              <div class="flex items-center justify-between">
                <span :class="isDark ? 'text-slate-400' : 'text-slate-500'">PPPoE Baru</span>
                <span class="font-medium tabular-nums" :class="isDark ? 'text-slate-200' : 'text-slate-800'">21 user</span>
              </div>
              <div class="flex items-center justify-between">
                <span :class="isDark ? 'text-slate-400' : 'text-slate-500'">Import .rsc</span>
                <span class="font-medium tabular-nums" :class="isDark ? 'text-[#38BDF8]' : 'text-[#0060B6]'">140 user</span>
              </div>
              <div class="flex items-center justify-between">
                <span :class="isDark ? 'text-slate-400' : 'text-slate-500'">Voucher Terjual</span>
                <span class="font-medium text-emerald-500 tabular-nums">385 pcs</span>
              </div>
            </div>
          </div>

          <div
            class="rounded-lg border p-4"
            :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
          >
            <div class="flex items-center justify-between">
              <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Status Pelanggan</span>
              <span class="text-[11px] tabular-nums" :class="isDark ? 'text-slate-500' : 'text-slate-400'">491 total</span>
            </div>
            <div class="mt-3 space-y-2.5">
              <div>
                <div class="mb-1 flex justify-between text-[11px] tabular-nums">
                  <span :class="isDark ? 'text-slate-400' : 'text-slate-600'">Aktif</span>
                  <span class="font-medium text-emerald-500">458 (93%)</span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full" :class="isDark ? 'bg-[#161E2E]' : 'bg-slate-100'">
                  <div class="h-full rounded-full bg-emerald-500" style="width: 93%" />
                </div>
              </div>
              <div>
                <div class="mb-1 flex justify-between text-[11px] tabular-nums">
                  <span :class="isDark ? 'text-slate-400' : 'text-slate-600'">Isolir</span>
                  <span class="font-medium text-amber-500">24 (5%)</span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full" :class="isDark ? 'bg-[#161E2E]' : 'bg-slate-100'">
                  <div class="h-full rounded-full bg-amber-500" style="width: 14%" />
                </div>
              </div>
              <div>
                <div class="mb-1 flex justify-between text-[11px] tabular-nums">
                  <span :class="isDark ? 'text-slate-400' : 'text-slate-600'">Suspend</span>
                  <span class="font-medium text-rose-500">9 (2%)</span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full" :class="isDark ? 'bg-[#161E2E]' : 'bg-slate-100'">
                  <div class="h-full rounded-full bg-rose-500" style="width: 6%" />
                </div>
              </div>
            </div>
          </div>

          <div
            class="rounded-lg border p-4"
            :class="isDark ? 'border-slate-400/[0.12] bg-[#0F1520]' : 'border-slate-200 bg-white'"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs font-medium" :class="isDark ? 'text-slate-400' : 'text-slate-500'">Capaian Tagihan 7 Hari</span>
              <span class="text-[11px] font-mono tabular-nums" :class="isDark ? 'text-[#38BDF8]' : 'text-[#0060B6]'">
                {{ hoveredBar !== null ? chartDays[hoveredBar].label : 'Sen–Min' }}
              </span>
            </div>

            <div class="mt-4 flex h-24 items-end justify-between gap-2">
              <div
                v-for="(bar, idx) in chartDays"
                :key="bar.day"
                class="flex flex-1 flex-col items-center gap-1.5"
                @mouseenter="hoveredBar = idx"
                @mouseleave="hoveredBar = null"
              >
                <div class="relative flex h-16 w-full items-end justify-center">
                  <div
                    class="w-full max-w-[16px] rounded-t"
                    :style="{ height: bar.total + '%' }"
                    :class="isDark ? 'bg-[#161E2E]' : 'bg-slate-100'"
                  >
                    <div
                      class="absolute bottom-0 left-1/2 w-full max-w-[16px] -translate-x-1/2 rounded-t transition-colors"
                      :style="{ height: bar.paid + '%' }"
                      :class="hoveredBar === idx ? 'bg-[#0060B6]' : 'bg-[#009CDC]'"
                    />
                  </div>
                </div>
                <span class="text-[10px] font-mono" :class="isDark ? 'text-slate-500' : 'text-slate-500'">
                  {{ bar.day }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
