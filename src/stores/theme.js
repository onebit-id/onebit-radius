import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export const useThemeStore = defineStore('theme', () => {
  const currentTheme = ref('light')

  function initTheme() {
    if (typeof window !== 'undefined') {
      const saved = localStorage.getItem('onebit_theme')
      if (saved === 'dark' || saved === 'light') {
        currentTheme.value = saved
      } else {
        currentTheme.value = 'light'
      }
      applyTheme()
    }
  }

  function applyTheme() {
    if (typeof document !== 'undefined') {
      if (currentTheme.value === 'dark') {
        document.documentElement.classList.add('dark')
      } else {
        document.documentElement.classList.remove('dark')
      }
    }
  }

  function toggleTheme() {
    currentTheme.value = currentTheme.value === 'dark' ? 'light' : 'dark'
    if (typeof window !== 'undefined') {
      localStorage.setItem('onebit_theme', currentTheme.value)
    }
    applyTheme()
  }

  function setTheme(mode) {
    if (mode === 'dark' || mode === 'light') {
      currentTheme.value = mode
      if (typeof window !== 'undefined') {
        localStorage.setItem('onebit_theme', mode)
      }
      applyTheme()
    }
  }

  const isDark = computed(() => currentTheme.value === 'dark')

  initTheme()

  return {
    currentTheme,
    isDark,
    toggleTheme,
    setTheme,
    initTheme,
  }
})
