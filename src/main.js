import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './style.css'
import App from './App.vue'
import router from './router'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)
app.use(router)

// Initialize theme immediately
import { useThemeStore } from './stores/theme.js'
useThemeStore(pinia)

// Logo aplikasi mengikuti logo ISP (fallback: logo Onebit)
import { useBrandingStore } from './stores/branding.js'
useBrandingStore(pinia).load()

app.mount('#app')
