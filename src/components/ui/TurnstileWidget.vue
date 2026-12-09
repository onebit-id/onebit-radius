<script setup>
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useThemeStore } from '../../stores/theme.js'

const props = defineProps({
  modelValue: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'error', 'configured'])

const theme = useThemeStore()
const siteKey = ref((import.meta.env.VITE_TURNSTILE_SITE_KEY || '').trim())
const container = ref(null)
let widgetId = null

function loadScript() {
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

async function render() {
  if (!siteKey.value || !container.value) return
  try {
    const turnstile = await loadScript()
    if (!turnstile || !container.value) return
    if (widgetId !== null) {
      turnstile.remove(widgetId)
      widgetId = null
    }
    emit('update:modelValue', '')
    widgetId = turnstile.render(container.value, {
      sitekey: siteKey.value,
      theme: theme.isDark ? 'dark' : 'light',
      callback: (token) => {
        emit('update:modelValue', token)
        emit('error', null)
      },
      'expired-callback': () => emit('update:modelValue', ''),
      'error-callback': () => emit('update:modelValue', ''),
    })
  } catch (e) {
    emit('error', e.message)
  }
}

function reset() {
  emit('update:modelValue', '')
  if (typeof window !== 'undefined' && window.turnstile && widgetId !== null) {
    window.turnstile.reset(widgetId)
  }
}

defineExpose({ reset, siteKey })

onMounted(async () => {
  if (!siteKey.value) {
    try {
      const res = await fetch('/api/public/auth-config')
      if (res.ok) {
        const data = await res.json()
        if (data?.turnstileSiteKey) {
          siteKey.value = data.turnstileSiteKey.trim()
        }
      }
    } catch {
      // Optional runtime fallback
    }
  }
  emit('configured', Boolean(siteKey.value))
  if (siteKey.value) {
    await nextTick()
    render()
  }
})

watch(() => theme.isDark, () => {
  if (siteKey.value) render()
})

onBeforeUnmount(() => {
  if (typeof window !== 'undefined' && window.turnstile && widgetId !== null) {
    window.turnstile.remove(widgetId)
    widgetId = null
  }
})
</script>

<template>
  <div v-if="siteKey" class="pt-1 flex justify-center">
    <div ref="container"></div>
  </div>
</template>
