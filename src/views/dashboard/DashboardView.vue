<script setup>
import { ref, onMounted } from 'vue'
import { Box, Mail, Eye, BarChart3, Users, Wifi, Server, UserMinus } from '@lucide/vue'
import { useAuthStore } from '../../stores/auth'
import { getDashboardStats } from '../../api/dashboard'
import EarningCard from '../../components/dashboard/EarningCard.vue'
import StatCard from '../../components/dashboard/StatCard.vue'
import TotalUsersCard from '../../components/dashboard/TotalUsersCard.vue'
import WebTrafficCard from '../../components/dashboard/WebTrafficCard.vue'
import SalesAnalyticsCard from '../../components/dashboard/SalesAnalyticsCard.vue'

const auth = useAuthStore()
const stats = ref({
  totalCustomers: 0,
  onlineCustomers: 0,
  offlineCustomers: 0,
  totalNas: 0,
  weeklyEarnings: 0,
  weeklyEarningsGrowthPct: 0,
  monthlyEarnings: 0,
  monthlyUnpaid: 0,
  newCustomersThisMonth: 0,
  newCustomersGrowthPct: 0,
  isolatedCustomers: 0,
  isolatedGrowthPct: 0,
  suspendedCustomers: 0,
  totalActiveCustomers: 0,
  weeklyDailySales: [],
  targetProgressPct: 0,
})

const loading = ref(true)

async function fetchStats() {
  loading.value = true
  try {
    const data = await getDashboardStats()
    stats.value = data
  } catch (error) {
    console.error('Failed to fetch dashboard stats:', error)
  } finally {
    loading.value = false
  }
}

onMounted(fetchStats)
</script>

<template>
  <div class="space-y-4">
    <div>
      <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">
        Ringkasan Jaringan &amp; Billing
      </h1>
      <p class="text-xs text-zinc-500 mt-0.5">
        Ringkasan jaringan dan billing RADIUS hari ini.
      </p>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4 items-stretch">
      <div class="lg:col-span-2">
        <EarningCard :stats="stats" :loading="loading" />
      </div>

      <div class="grid grid-cols-2 gap-3">
        <StatCard
          title="Total Pelanggan"
          :value="loading ? '...' : stats.totalCustomers.toString()"
          subtext="Terdaftar"
          dot-color="neutral"
          :icon="Users"
          to="/pppoe-user"
        />
        <StatCard
          title="Online Live"
          :value="loading ? '...' : stats.onlineCustomers.toString()"
          :subtext="stats.totalCustomers > 0 ? `${Math.round((stats.onlineCustomers / stats.totalCustomers) * 100)}% aktif` : '0% aktif'"
          dot-color="emerald"
          :icon="Wifi"
          to="/pppoe-user"
        />
        <StatCard
          title="Offline"
          :value="loading ? '...' : stats.offlineCustomers.toString()"
          :subtext="stats.totalCustomers > 0 ? `${Math.round((stats.offlineCustomers / stats.totalCustomers) * 100)}% offline` : '0% offline'"
          dot-color="rose"
          :icon="UserMinus"
          to="/pppoe-user"
        />
        <StatCard
          title="Total NAS"
          :value="loading ? '...' : stats.totalNas.toString()"
          subtext="Router MikroTik"
          dot-color="neutral"
          :icon="Server"
          to="/nas"
        />
      </div>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4 items-stretch">
      <TotalUsersCard :stats="stats" :loading="loading" />
      <WebTrafficCard :stats="stats" :loading="loading" />
      <SalesAnalyticsCard :stats="stats" :loading="loading" @refresh="fetchStats" />
    </div>
  </div>
</template>
