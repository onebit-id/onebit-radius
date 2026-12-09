<script setup>
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../../stores/auth.js'
import { useThemeStore } from '../../stores/theme.js'
import { useBrandingStore } from '../../stores/branding.js'
import ThemeSwitcher from '../../components/ui/ThemeSwitcher.vue'

const auth = useAuthStore()
const theme = useThemeStore()
const branding = useBrandingStore()
const router = useRouter()

const username = ref('')
const password = ref('')
const error = ref(null)
const submitting = ref(false)

// Cloudflare Turnstile state
const turnstileSiteKey = ref((import.meta.env.VITE_TURNSTILE_SITE_KEY || '').trim())
const turnstileToken = ref('')
const turnstileContainer = ref(null)
let widgetId = null

function loadTurnstileScript() {
  if (typeof window === 'undefined') return Promise.reject(new Error('No window'))
  if (window.turnstile) return Promise.resolve(window.turnstile)

  return new Promise((resolve, reject) => {
    const existing = document.querySelector('script[data-cf-turnstile]')
    if (existing) {
      existing.addEventListener('load', () => resolve(window.turnstile))
      existing.addEventListener('error', () => reject(new Error('Gagal memuat Cloudflare Turnstile')))
      return
    }
    const script = document.createElement('script')
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    script.async = true
    script.defer = true
    script.setAttribute('data-cf-turnstile', 'true')
    script.onload = () => resolve(window.turnstile)
    script.onerror = () => reject(new Error('Gagal memuat Cloudflare Turnstile'))
    document.head.appendChild(script)
  })
}

async function renderTurnstile() {
  if (!turnstileSiteKey.value || !turnstileContainer.value) return
  try {
    const turnstile = await loadTurnstileScript()
    if (!turnstile || !turnstileContainer.value) return
    if (widgetId !== null) {
      turnstile.remove(widgetId)
      widgetId = null
    }
    turnstileToken.value = ''
    widgetId = turnstile.render(turnstileContainer.value, {
      sitekey: turnstileSiteKey.value,
      theme: theme.isDark ? 'dark' : 'light',
      callback: (token) => {
        turnstileToken.value = token
        error.value = null
      },
      'expired-callback': () => {
        turnstileToken.value = ''
      },
      'error-callback': () => {
        turnstileToken.value = ''
      },
    })
  } catch (e) {
    error.value = e.message
  }
}

function resetTurnstile() {
  turnstileToken.value = ''
  if (typeof window !== 'undefined' && window.turnstile && widgetId !== null) {
    window.turnstile.reset(widgetId)
  }
}

onMounted(async () => {
  if (!turnstileSiteKey.value) {
    try {
      const res = await fetch('/api/public/auth-config')
      if (res.ok) {
        const data = await res.json()
        if (data?.turnstileSiteKey) {
          turnstileSiteKey.value = data.turnstileSiteKey.trim()
        }
      }
    } catch {
      // Optional runtime fallback; ignore if backend unreachable
    }
  }
  if (turnstileSiteKey.value) {
    await nextTick()
    renderTurnstile()
  }
})

watch(
  () => theme.isDark,
  () => {
    if (turnstileSiteKey.value) {
      renderTurnstile()
    }
  }
)

onBeforeUnmount(() => {
  if (typeof window !== 'undefined' && window.turnstile && widgetId !== null) {
    window.turnstile.remove(widgetId)
    widgetId = null
  }
})

async function handleSubmit() {
  if (turnstileSiteKey.value && !turnstileToken.value) {
    error.value = 'Silakan selesaikan verifikasi Cloudflare Turnstile terlebih dahulu.'
    return
  }

  submitting.value = true
  error.value = null
  try {
    await auth.login(username.value, password.value, turnstileToken.value)
    router.push('/')
  } catch (e) {
    error.value = e.message
    resetTurnstile()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="relative h-full min-h-screen flex items-center justify-center bg-[#F8FAFC] px-4 font-sans transition-colors">
    <!-- Top-right theme switcher -->
    <div class="absolute top-4 right-4">
      <ThemeSwitcher show-label />
    </div>

    <div class="w-full max-w-sm">
      <div class="flex flex-col items-center justify-center mb-8 gap-2">
        <img
          :src="branding.logoFor(theme.isDark)"
          :alt="branding.altText"
          class="h-10 w-auto object-contain transition-all"
        />
        <span class="text-xs uppercase tracking-widest text-slate-500 font-bold font-mono">
          RADIUS Management System
        </span>
      </div>

      <form
        class="bg-white rounded-lg border border-zinc-200 shadow-sm p-6 space-y-4 transition-colors"
        @submit.prevent="handleSubmit"
      >
        <h1 class="text-lg font-bold text-slate-900">Sign in ke Admin</h1>

        <div v-if="error" class="p-3 bg-rose-50 border border-rose-200 rounded-lg text-rose-700 text-xs">
          {{ error }}
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700 mb-1">Username</label>
          <input
            v-model="username"
            type="text"
            required
            autofocus
            placeholder="Masukkan username admin"
            class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700 mb-1">Password</label>
          <input
            v-model="password"
            type="password"
            required
            placeholder="Masukkan password admin"
            class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
          />
        </div>

        <!-- Cloudflare Turnstile Widget -->
        <div v-if="turnstileSiteKey" class="flex justify-center pt-1">
          <div ref="turnstileContainer" />
        </div>

        <button
          type="submit"
          :disabled="submitting || (!!turnstileSiteKey && !turnstileToken)"
          class="w-full rounded-lg bg-blue-600 hover:bg-blue-500 disabled:opacity-50 text-white text-sm font-semibold px-3 py-2.5 shadow-md shadow-blue-600/25 transition-all cursor-pointer"
        >
          {{ submitting ? 'Signing in...' : 'Sign in' }}
        </button>
      </form>
    </div>
  </div>
</template>
