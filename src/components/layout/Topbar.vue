<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { Menu, Search, Bell, LogOut, Building2, ArrowRight, CheckCircle2, ChevronDown, Check } from '@lucide/vue'
import { useAuthStore } from '../../stores/auth.js'
import { useThemeStore } from '../../stores/theme.js'
import { useBrandingStore } from '../../stores/branding.js'
import { useTenantStore } from '../../stores/tenant.js'
import { menuGroups } from '../../data/menu.js'
import ThemeSwitcher from '../ui/ThemeSwitcher.vue'

defineEmits(['toggle-sidebar'])

const auth = useAuthStore()
const theme = useThemeStore()
const branding = useBrandingStore()
const tenantStore = useTenantStore()
const router = useRouter()

const searchQuery = ref('')
const searchFocused = ref(false)
const searchInputRef = ref(null)
const notifOpen = ref(false)
const tenantMenuOpen = ref(false)
const tenantSearch = ref('')
const tenantDropdownRef = ref(null)

const selectedTenantLabel = computed(() => {
  const id = tenantStore.selectedTenantId
  if (!id || id === 'all') return 'Semua Tenant'
  const found = tenantStore.tenants.find((t) => String(t.id) === String(id))
  return found?.name || 'Semua Tenant'
})

const filteredTenants = computed(() => {
  const q = tenantSearch.value.trim().toLowerCase()
  if (!q) return tenantStore.tenants
  return tenantStore.tenants.filter((t) => t.name.toLowerCase().includes(q))
})

const initials = computed(() => {
  const name = auth.user?.username ?? '?'
  return name.slice(0, 2).toUpperCase()
})

const searchableItems = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const items = []
  for (const group of menuGroups) {
    for (const item of group.items) {
      if (!item.roles.includes(auth.role)) continue
      if (!q || item.label.toLowerCase().includes(q) || group.title.toLowerCase().includes(q)) {
        items.push({ ...item, group: group.title })
      }
    }
  }
  return items.slice(0, 8)
})

function navigateToItem(item) {
  searchQuery.value = ''
  searchFocused.value = false
  searchInputRef.value?.blur()
  router.push(item.to)
}

function handleSearchEnter() {
  if (searchableItems.value.length > 0) {
    navigateToItem(searchableItems.value[0])
  }
}

function handleGlobalKeydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    searchInputRef.value?.focus()
    searchFocused.value = true
  } else if (e.key === 'Escape') {
    searchFocused.value = false
    notifOpen.value = false
    tenantMenuOpen.value = false
    searchInputRef.value?.blur()
  }
}

function handleClickOutside(e) {
  if (tenantDropdownRef.value && !tenantDropdownRef.value.contains(e.target)) {
    tenantMenuOpen.value = false
  }
}

onMounted(() => {
  if (auth.role === 'superadmin') {
    tenantStore.fetchTenants()
  }
  window.addEventListener('keydown', handleGlobalKeydown)
  window.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleGlobalKeydown)
  window.removeEventListener('click', handleClickOutside)
})

function handleTenantChange(val) {
  tenantMenuOpen.value = false
  if (String(val) === String(tenantStore.selectedTenantId || 'all')) return
  tenantStore.setTenantId(val)
  window.location.reload()
}

function handleLogout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <header class="relative h-14 shrink-0 bg-white border-b border-zinc-200 flex items-center gap-3 px-4 z-30 transition-colors">
    <button
      class="p-1.5 rounded-md text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 transition-colors"
      @click="$emit('toggle-sidebar')"
      title="Toggle Menu"
    >
      <Menu class="w-4 h-4" :stroke-width="1.75" />
    </button>

    <div class="flex items-center gap-2 shrink-0">
      <img
        :src="branding.logoFor(theme.isDark)"
        :alt="branding.altText"
        class="h-6 w-auto object-contain transition-all"
      />
      <span class="hidden xs:inline-block text-[10px] font-semibold tracking-wider uppercase px-1.5 py-0.5 rounded-full bg-[#009CDC]/10 text-[#0077B6] dark:text-[#009CDC] border border-[#009CDC]/25">
        RADIUS
      </span>
    </div>

    <!-- Superadmin Tenant Switcher -->
    <div v-if="auth.role === 'superadmin'" ref="tenantDropdownRef" class="relative shrink-0">
      <button
        type="button"
        class="flex items-center gap-2 h-8 px-2.5 rounded-md border transition-colors text-left"
        :class="
          tenantMenuOpen
            ? 'bg-zinc-100 border-zinc-400 text-zinc-900'
            : 'bg-zinc-50 hover:bg-zinc-100 border-zinc-200 text-zinc-700'
        "
        title="Pilih Lingkup Tenant"
        @click="tenantMenuOpen = !tenantMenuOpen; tenantSearch = ''"
      >
        <Building2 class="w-3.5 h-3.5 text-zinc-500 shrink-0" />
        <span class="hidden md:inline text-[11px] font-normal text-zinc-400">Tenant:</span>
        <span class="text-xs font-medium truncate max-w-[110px] sm:max-w-[160px]">
          {{ selectedTenantLabel }}
        </span>
        <ChevronDown
          class="w-3.5 h-3.5 text-zinc-400 shrink-0 transition-transform duration-150"
          :class="tenantMenuOpen ? 'rotate-180 text-zinc-700' : ''"
        />
      </button>

      <!-- Tenant Dropdown Menu -->
      <div
        v-if="tenantMenuOpen"
        class="absolute left-0 top-full mt-1.5 w-64 bg-white border border-zinc-200 rounded-lg shadow-lg py-1 z-50 overflow-hidden"
      >
        <div class="px-3 py-1.5 text-[11px] font-medium text-zinc-400">
          Lingkup Tenant
        </div>

        <div v-if="tenantStore.tenants.length > 5" class="px-2 pb-1.5">
          <div class="relative">
            <Search class="w-3.5 h-3.5 text-zinc-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
            <input
              v-model="tenantSearch"
              type="text"
              placeholder="Cari tenant..."
              class="w-full bg-zinc-50 border border-zinc-200 rounded-md pl-8 pr-2.5 py-1 text-xs text-zinc-800 placeholder:text-zinc-400 outline-none focus:bg-white focus:border-[var(--color-onebit-primary)]"
            />
          </div>
        </div>

        <div class="max-h-60 overflow-y-auto px-1 space-y-0.5">
          <button
            type="button"
            class="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-md text-xs transition-colors"
            :class="
              !tenantStore.selectedTenantId || tenantStore.selectedTenantId === 'all'
                ? 'bg-zinc-100 text-zinc-950 font-medium'
                : 'text-zinc-600 hover:bg-zinc-50'
            "
            @click="handleTenantChange('all')"
          >
            <span class="truncate">Semua Tenant (Global)</span>
            <Check
              v-if="!tenantStore.selectedTenantId || tenantStore.selectedTenantId === 'all'"
              class="w-3.5 h-3.5 text-zinc-700 shrink-0"
            />
          </button>

          <div class="my-1 border-t border-zinc-100"></div>

          <button
            v-for="t in filteredTenants"
            :key="t.id"
            type="button"
            class="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-md text-xs transition-colors"
            :class="
              String(tenantStore.selectedTenantId) === String(t.id)
                ? 'bg-zinc-100 text-zinc-950 font-medium'
                : 'text-zinc-600 hover:bg-zinc-50'
            "
            @click="handleTenantChange(String(t.id))"
          >
            <span class="truncate">{{ t.name }}</span>
            <Check
              v-if="String(tenantStore.selectedTenantId) === String(t.id)"
              class="w-3.5 h-3.5 text-zinc-700 shrink-0"
            />
          </button>

          <p v-if="filteredTenants.length === 0" class="px-2.5 py-3 text-center text-xs text-zinc-400">
            Tenant tidak ditemukan
          </p>
        </div>
      </div>
    </div>

    <!-- Command / Menu Quick Search -->
    <div class="flex-1 max-w-sm mx-auto relative hidden sm:block">
      <Search class="w-3.5 h-3.5 text-zinc-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
      <input
        ref="searchInputRef"
        v-model="searchQuery"
        type="text"
        placeholder="Cari menu cepat..."
        class="w-full h-8 bg-zinc-50 border border-zinc-200 rounded-md pl-8 pr-14 text-xs text-zinc-800 placeholder:text-zinc-400 outline-none focus:bg-white focus:border-[var(--color-onebit-primary)] transition-colors"
        @focus="searchFocused = true"
        @blur="setTimeout(() => (searchFocused = false), 150)"
        @keydown.enter.prevent="handleSearchEnter"
      />
      <kbd class="hidden md:inline-flex items-center gap-0.5 absolute right-2 top-1/2 -translate-y-1/2 px-1.5 py-0.5 text-[10px] font-medium text-zinc-400 bg-white border border-zinc-200 rounded">
        Ctrl K
      </kbd>

      <!-- Search Results Dropdown -->
      <div
        v-if="searchFocused && searchableItems.length > 0"
        class="absolute left-0 right-0 top-full mt-1.5 bg-white border border-zinc-200 rounded-lg shadow-lg py-1 z-50 overflow-hidden"
      >
        <div class="px-3 py-1 text-[11px] font-medium text-zinc-400">
          Navigasi Cepat
        </div>
        <button
          v-for="item in searchableItems"
          :key="item.to"
          type="button"
          class="w-full flex items-center justify-between px-3 py-1.5 text-left text-xs hover:bg-zinc-50 transition-colors"
          @mousedown.prevent="navigateToItem(item)"
        >
          <span class="flex items-center gap-2 text-zinc-700 font-medium">
            <component :is="item.icon" class="w-3.5 h-3.5 text-zinc-500 shrink-0" />
            <span>{{ item.label }}</span>
          </span>
          <span class="flex items-center gap-1 text-[11px] text-zinc-400">
            {{ item.group }}
            <ArrowRight class="w-3 h-3" />
          </span>
        </button>
      </div>
      <div
        v-else-if="searchFocused && searchQuery.trim().length > 0"
        class="absolute left-0 right-0 top-full mt-1.5 bg-white border border-zinc-200 rounded-lg shadow-lg p-3 text-center text-xs text-zinc-500 z-50"
      >
        Menu "{{ searchQuery }}" tidak ditemukan.
      </div>
    </div>

    <div class="ml-auto flex items-center gap-1.5 sm:gap-2">
      <!-- Theme Switcher -->
      <ThemeSwitcher />

      <!-- Notifications Dropdown -->
      <div class="relative">
        <button
          class="relative p-1.5 rounded-md text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 transition-colors"
          title="Notifikasi"
          @click="notifOpen = !notifOpen"
        >
          <Bell class="w-4 h-4" :stroke-width="1.75" />
        </button>

        <div
          v-if="notifOpen"
          class="absolute right-0 top-full mt-1.5 w-72 bg-white border border-zinc-200 rounded-lg shadow-lg p-4 z-50"
        >
          <div class="flex items-center justify-between pb-2 border-b border-zinc-100">
            <span class="text-xs font-semibold text-zinc-900">Notifikasi</span>
            <button class="text-[11px] text-zinc-500 hover:text-zinc-900" @click="notifOpen = false">Tutup</button>
          </div>
          <div class="py-5 flex flex-col items-center text-center gap-1.5">
            <CheckCircle2 class="w-6 h-6 text-emerald-500" />
            <p class="text-xs font-medium text-zinc-700">Semua sistem berjalan normal</p>
            <p class="text-[11px] text-zinc-400">Belum ada notifikasi baru saat ini.</p>
          </div>
        </div>
      </div>

      <div class="flex items-center gap-2 pl-2 border-l border-zinc-200">
        <div class="relative">
          <div class="w-7 h-7 rounded-full bg-zinc-100 border border-zinc-200 flex items-center justify-center text-[11px] font-semibold text-zinc-700">
            {{ initials }}
          </div>
          <span class="absolute -bottom-0.5 -right-0.5 w-2 h-2 rounded-full bg-emerald-500 ring-2 ring-white dark:ring-[#111114]"></span>
        </div>
        <div class="hidden md:flex flex-col leading-tight">
          <span class="text-xs font-medium text-zinc-800">{{ auth.user?.username }}</span>
          <span class="text-[10px] text-zinc-400 capitalize">{{ auth.user?.role?.replace('_', ' ') }}</span>
        </div>
      </div>

      <button
        class="p-1.5 rounded-md text-zinc-400 hover:bg-rose-50 hover:text-rose-600 transition-colors"
        title="Logout"
        @click="handleLogout"
      >
        <LogOut class="w-4 h-4" :stroke-width="1.75" />
      </button>
    </div>
  </header>
</template>
