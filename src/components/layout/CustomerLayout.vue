<script setup>
import { computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import {
  LayoutDashboard,
  FileText,
  LogOut,
  Wifi,
  User,
  ShieldCheck,
  Headphones,
  ExternalLink
} from '@lucide/vue'
import { useAuthStore } from '../../stores/auth.js'
import { useThemeStore } from '../../stores/theme.js'
import { useBrandingStore } from '../../stores/branding.js'
import ThemeSwitcher from '../ui/ThemeSwitcher.vue'

const auth = useAuthStore()
const theme = useThemeStore()
const branding = useBrandingStore()
const router = useRouter()
const route = useRoute()

const customer = computed(() => auth.user || {})

function handleLogout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-screen bg-[#F8FAFC] dark:bg-[#090D14] text-slate-800 dark:text-slate-100 flex flex-col font-sans selection:bg-blue-600 selection:text-white transition-colors duration-200">
    <!-- Top Navigation Bar -->
    <header class="sticky top-0 z-40 bg-white/95 dark:bg-[#0F1520]/95 backdrop-blur-md border-b border-slate-200 dark:border-slate-400/[0.12] shadow-sm transition-colors duration-200">
      <div class="max-w-6xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-4">
        <!-- Logo / Brand -->
        <div class="flex items-center gap-3">
          <img
            :src="branding.logoFor(theme.isDark)"
            :alt="branding.altText"
            class="h-8 w-auto object-contain transition-all"
          />
          <span class="text-[10px] uppercase font-bold tracking-wider px-2.5 py-0.5 rounded-full bg-sky-50 dark:bg-sky-950/60 text-blue-600 dark:text-blue-400 border border-blue-200 dark:border-blue-800 transition-colors">
            Portal Pelanggan
          </span>
        </div>

        <!-- Navigation Links -->
        <nav class="hidden md:flex items-center gap-1.5">
          <router-link
            to="/dashboard"
            class="flex items-center gap-2 px-3.5 py-2 rounded-lg text-xs font-semibold transition-all duration-200"
            :class="(route.path === '/dashboard' || route.path === '/customer/dashboard' || route.path === '/')
              ? 'bg-blue-600 text-white shadow-sm shadow-blue-600/30'
              : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/60'"
          >
            <LayoutDashboard class="w-4 h-4" />
            <span>Dashboard</span>
          </router-link>

          <router-link
            to="/invoices"
            class="flex items-center gap-2 px-3.5 py-2 rounded-lg text-xs font-semibold transition-all duration-200"
            :class="(route.path === '/invoices' || route.path === '/customer/invoices')
              ? 'bg-blue-600 text-white shadow-sm shadow-blue-600/30'
              : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/60'"
          >
            <FileText class="w-4 h-4" />
            <span>Tagihan & Invoice</span>
          </router-link>
        </nav>

        <!-- Right Side: Customer Info & Logout -->
        <div class="flex items-center gap-3">
          <div class="hidden sm:flex flex-col text-right">
            <span class="text-xs font-bold text-slate-800 dark:text-slate-100 max-w-[160px] truncate">
              {{ customer.name || customer.fullName || customer.username || 'Pelanggan' }}
            </span>
            <span class="text-[11px] font-mono text-blue-600 dark:text-blue-400 font-semibold">
              CID: {{ customer.username || '-' }}
            </span>
          </div>

          <!-- Theme Switcher -->
          <ThemeSwitcher />

          <button
            @click="handleLogout"
            title="Keluar dari Portal"
            class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium text-slate-600 dark:text-slate-300 hover:text-rose-600 dark:hover:text-rose-400 bg-slate-50 dark:bg-slate-800/80 hover:bg-rose-50 dark:hover:bg-rose-950/40 border border-slate-200 dark:border-slate-400/[0.12] hover:border-rose-200 transition-colors cursor-pointer"
          >
            <LogOut class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Keluar</span>
          </button>
        </div>
      </div>

      <!-- Mobile Bottom/Sub Navigation Bar -->
      <div class="md:hidden border-t border-slate-200 dark:border-slate-400/[0.12] bg-white/95 dark:bg-[#0F1520]/95 px-4 py-2 flex items-center justify-around gap-2 transition-colors">
        <router-link
          to="/dashboard"
          class="flex-1 py-1.5 flex flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-medium transition-colors"
          :class="(route.path === '/dashboard' || route.path === '/customer/dashboard' || route.path === '/')
            ? 'text-blue-600 dark:text-blue-400 bg-sky-50 dark:bg-sky-950/60 font-bold'
            : 'text-slate-600 dark:text-slate-400'"
        >
          <LayoutDashboard class="w-4 h-4" />
          <span>Dashboard</span>
        </router-link>

        <router-link
          to="/invoices"
          class="flex-1 py-1.5 flex flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-medium transition-colors"
          :class="(route.path === '/invoices' || route.path === '/customer/invoices')
            ? 'text-blue-600 dark:text-blue-400 bg-sky-50 dark:bg-sky-950/60 font-bold'
            : 'text-slate-600 dark:text-slate-400'"
        >
          <FileText class="w-4 h-4" />
          <span>Tagihan</span>
        </router-link>
      </div>
    </header>

    <!-- Main Content Area -->
    <main class="flex-1 max-w-6xl w-full mx-auto p-4 sm:p-6 lg:p-8">
      <router-view />
    </main>

    <!-- Footer -->
    <footer class="mt-auto border-t border-slate-200 dark:border-slate-400/[0.12] bg-white dark:bg-[#0F1520] py-6 text-center text-xs text-slate-500 dark:text-slate-400 transition-colors duration-200">
      <div class="max-w-6xl mx-auto px-4 flex flex-col sm:flex-row items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <ShieldCheck class="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <span class="font-medium text-slate-600 dark:text-slate-300">Portal Mandiri Resmi Pelanggan ONEBIT RADIUS</span>
        </div>
        <div class="flex items-center gap-4 text-slate-500 dark:text-slate-400">
          <a
            href="https://wa.me/6281234567890"
            target="_blank"
            class="hover:text-emerald-600 dark:hover:text-emerald-400 inline-flex items-center gap-1 transition-colors font-medium"
          >
            <Headphones class="w-3.5 h-3.5" />
            <span>Pusat Bantuan WhatsApp</span>
          </a>
        </div>
      </div>
    </footer>
  </div>
</template>
