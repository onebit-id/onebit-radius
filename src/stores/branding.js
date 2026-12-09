import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

// Built-in Onebit logos, used whenever the ISP hasn't uploaded its own.
const DEFAULT_LOGO = '/onebit-logo-dark.png'
const DEFAULT_LOGO_DARK = '/onebit-logo-white.png'
const DEFAULT_FAVICON = '/favicon.png'

// Application branding of the ISP that owns this installation
// (Pengaturan → Profil ISP). Public: also used on the login screens.
export const useBrandingStore = defineStore('branding', () => {
  const ispName = ref('')
  const logo = ref('')
  const logoDark = ref('')

  const hasCustomLogo = computed(() => Boolean(logo.value))
  const altText = computed(() => ispName.value || 'Onebit Digital Service')

  function logoFor(isDark) {
    if (!logo.value) return isDark ? DEFAULT_LOGO_DARK : DEFAULT_LOGO
    return isDark ? logoDark.value || logo.value : logo.value
  }

  function applyFavicon() {
    if (typeof document === 'undefined') return
    let link = document.querySelector('link[rel="icon"]')
    if (!link) {
      link = document.createElement('link')
      link.rel = 'icon'
      document.head.appendChild(link)
    }
    const href = logo.value || DEFAULT_FAVICON
    link.type = href.startsWith('data:') ? href.slice(5, href.indexOf(';')) : 'image/png'
    link.href = href
  }

  function set(b = {}) {
    ispName.value = b.ispName || ''
    logo.value = b.logo || ''
    logoDark.value = b.logoDark || ''
    applyFavicon()
  }

  async function load() {
    try {
      const res = await fetch('/api/public/branding')
      if (res.ok) set(await res.json())
    } catch {
      // keep the Onebit defaults when the API is unreachable
    }
  }

  return { ispName, logo, logoDark, hasCustomLogo, altText, logoFor, set, load }
})
