<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { X } from '@lucide/vue'
import { menuGroups } from '../../data/menu.js'
import { useAuthStore } from '../../stores/auth.js'
import { useThemeStore } from '../../stores/theme.js'
import { useBrandingStore } from '../../stores/branding.js'

defineProps({
  isMobile: { type: Boolean, default: false },
})

defineEmits(['close'])

const route = useRoute()
const auth = useAuthStore()
const theme = useThemeStore()
const branding = useBrandingStore()

const visibleGroups = computed(() => {
  return menuGroups
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => item.roles.includes(auth.role)),
    }))
    .filter((group) => group.items.length > 0)
})

function isActive(to) {
  if (to === '/') return route.path === '/'
  return route.path === to || route.path.startsWith(to + '/')
}
</script>

<template>
  <aside
    class="w-60 shrink-0 bg-[#F1F5F9] border-r border-slate-200 flex flex-col py-3.5 transition-all"
    :class="isMobile ? 'fixed inset-y-0 left-0 z-50 shadow-xl' : ''"
  >
    <!-- Mobile Drawer Header -->
    <div v-if="isMobile" class="flex items-center justify-between px-4 pb-3 mb-2 border-b border-slate-200">
      <div class="flex items-center gap-2">
        <img
          :src="branding.logoFor(theme.isDark)"
          :alt="branding.altText"
          class="h-5 w-auto object-contain"
        />
        <span class="text-[10px] font-semibold tracking-wider uppercase px-1.5 py-0.5 rounded-full bg-[#009CDC]/10 text-[#0077B6] dark:text-[#009CDC] border border-[#009CDC]/25">
          RADIUS
        </span>
      </div>
      <button
        class="p-1.5 rounded-md text-slate-400 hover:bg-black/[0.05] hover:text-slate-700 transition-colors"
        @click="$emit('close')"
      >
        <X class="w-4 h-4" />
      </button>
    </div>

    <nav class="flex-1 px-2.5 space-y-5 overflow-y-auto">
      <div v-for="group in visibleGroups" :key="group.title" class="space-y-1">
        <div class="px-2.5 text-xs font-medium text-slate-400">
          {{ group.title }}
        </div>

        <div class="space-y-0.5">
          <RouterLink
            v-for="item in group.items"
            :key="item.to"
            :to="item.to"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-[13px] transition-colors border-l-2"
            :class="isActive(item.to)
              ? 'border-[#009CDC] bg-[#009CDC]/10 text-[#0077B6] dark:text-[#009CDC] font-medium'
              : 'border-transparent text-slate-600 hover:text-slate-900 hover:bg-black/[0.04] dark:hover:bg-white/[0.04] font-normal'"
          >
            <component
              :is="item.icon"
              class="w-4 h-4 shrink-0"
              :stroke-width="1.6"
              :class="isActive(item.to) ? 'text-[#009CDC]' : 'text-slate-500'"
            />
            <span class="truncate">{{ item.label }}</span>
          </RouterLink>
        </div>
      </div>
    </nav>
  </aside>
</template>
