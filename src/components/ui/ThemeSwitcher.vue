<script setup>
import { Sun, Moon } from '@lucide/vue'
import { useThemeStore } from '../../stores/theme.js'

const theme = useThemeStore()

defineProps({
  showLabel: {
    type: Boolean,
    default: false
  }
})
</script>

<template>
  <button
    type="button"
    @click="theme.toggleTheme()"
    class="flex items-center gap-1.5 p-1.5 rounded-md text-slate-500 hover:text-slate-800 hover:bg-slate-100 dark:hover:bg-white/[0.06] dark:hover:text-zinc-200 transition-colors focus:outline-none cursor-pointer"
    :title="theme.isDark ? 'Ganti ke Mode Terang (Light Mode)' : 'Ganti ke Mode Gelap (Dark Mode)'"
    aria-label="Toggle theme mode"
  >
    <Moon v-if="!theme.isDark" class="w-4 h-4 text-slate-600" />
    <Sun v-else class="w-4 h-4 text-amber-400" />
    <span v-if="showLabel" class="text-xs font-medium text-slate-700 dark:text-slate-300">
      {{ theme.isDark ? 'Light' : 'Dark' }}
    </span>
  </button>
</template>
