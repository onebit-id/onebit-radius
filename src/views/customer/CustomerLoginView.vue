<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  Wifi,
  Lock,
  User,
  ShieldCheck,
  AlertCircle,
  HelpCircle,
  ArrowRight,
  Headphones
} from '@lucide/vue'
import { useAuthStore } from '../../stores/auth.js'
import { useThemeStore } from '../../stores/theme.js'
import { useBrandingStore } from '../../stores/branding.js'
import ThemeSwitcher from '../../components/ui/ThemeSwitcher.vue'
import TurnstileWidget from '../../components/ui/TurnstileWidget.vue'

const auth = useAuthStore()
const theme = useThemeStore()
const branding = useBrandingStore()
const router = useRouter()

const username = ref('')
const password = ref('')
const error = ref(null)
const submitting = ref(false)
const showHelp = ref(false)
const turnstileToken = ref('')
const turnstileEnabled = ref(false)
const turnstileRef = ref(null)

async function handleLogin() {
  if (turnstileEnabled.value && !turnstileToken.value) {
    error.value = 'Silakan selesaikan verifikasi Cloudflare Turnstile terlebih dahulu.'
    return
  }

  submitting.value = true
  error.value = null
  try {
    await auth.loginCustomer(username.value.trim(), password.value, turnstileToken.value)
    router.push('/')
  } catch (e) {
    error.value = e.message || 'ID Pelanggan atau Password tidak cocok'
    turnstileRef.value?.reset()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-[#F8FAFC] dark:bg-[#090D14] flex flex-col justify-center items-center p-4 sm:p-6 font-sans relative overflow-hidden transition-colors">
    <!-- Top-right theme switcher -->
    <div class="absolute top-4 right-4 z-20">
      <ThemeSwitcher show-label />
    </div>

    <!-- Ambient glow lights -->
    <div class="absolute -top-32 -left-32 w-96 h-96 bg-blue-400/10 rounded-full blur-3xl pointer-events-none"></div>
    <div class="absolute -bottom-32 -right-32 w-96 h-96 bg-sky-400/10 rounded-full blur-3xl pointer-events-none"></div>

    <div class="w-full max-w-md relative z-10 space-y-6">
      <!-- Brand & Header -->
      <div class="text-center space-y-3">
        <div class="flex justify-center mb-2">
          <img
            :src="branding.logoFor(theme.isDark)"
            :alt="branding.altText"
            class="h-10 w-auto object-contain transition-all"
          />
        </div>
        <div class="inline-block px-3 py-1 rounded-full bg-sky-50 dark:bg-sky-950/60 border border-blue-200 dark:border-blue-800 text-blue-600 dark:text-blue-400 text-xs font-bold uppercase tracking-wider">
          Portal Pelanggan
        </div>
        <p class="text-slate-600 dark:text-slate-400 text-xs sm:text-sm max-w-xs mx-auto">
          Cek rincian tagihan, status koneksi, dan bayar internet secara mandiri & instan.
        </p>
      </div>

      <!-- Login Card -->
      <div class="bg-white dark:bg-[#0F1520] border border-slate-200 dark:border-slate-400/[0.12] rounded-2xl p-6 sm:p-8 shadow-xl space-y-5 transition-colors">
        <div v-if="error" class="p-3.5 bg-rose-50 dark:bg-rose-950/60 border border-rose-200 dark:border-rose-800 rounded-xl text-rose-700 dark:text-rose-300 text-xs flex items-start gap-2.5">
          <AlertCircle class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400 mt-0.5" />
          <span>{{ error }}</span>
        </div>

        <form @submit.prevent="handleLogin" class="space-y-4">
          <!-- Username / CID input -->
          <div>
            <label class="block text-xs font-semibold text-slate-700 dark:text-slate-200 mb-1.5 flex items-center justify-between">
              <span>ID Pelanggan (CID) / No. WhatsApp</span>
              <button
                type="button"
                @click="showHelp = !showHelp"
                class="text-[11px] text-blue-600 dark:text-blue-400 hover:text-blue-700 dark:hover:text-blue-300 flex items-center gap-1 font-normal transition-colors cursor-pointer"
              >
                <HelpCircle class="w-3.5 h-3.5" />
                <span>Bantuan CID</span>
              </button>
            </label>
            <div class="relative">
              <div class="absolute inset-y-0 left-0 pl-3.5 flex items-center pointer-events-none text-slate-400 dark:text-slate-500">
                <User class="w-4 h-4" />
              </div>
              <input
                v-model="username"
                type="text"
                required
                autofocus
                placeholder="Contoh: 00012345 atau 0812xxxx"
                class="w-full bg-white dark:bg-[#090D14] border border-slate-300 dark:border-slate-400/[0.12] rounded-xl pl-10 pr-3.5 py-2.5 text-sm text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              />
            </div>
          </div>

          <!-- Help accordion -->
          <div v-if="showHelp" class="p-3 bg-sky-50 dark:bg-[#161E2E] border border-blue-100 dark:border-slate-400/[0.08] rounded-xl text-[11px] text-slate-700 dark:text-slate-300 space-y-1">
            <p class="font-bold text-blue-700 dark:text-blue-400">Dimana menemukan ID Pelanggan (CID)?</p>
            <p class="text-slate-600 dark:text-slate-400">
              ID Pelanggan adalah username PPPoE internet rumah Anda. Anda juga dapat menggunakan nomor handphone/WhatsApp yang terdaftar saat pemasangan.
            </p>
          </div>

          <!-- Password input -->
          <div>
            <label class="block text-xs font-semibold text-slate-700 dark:text-slate-200 mb-1.5">
              Password Internet / Akun
            </label>
            <div class="relative">
              <div class="absolute inset-y-0 left-0 pl-3.5 flex items-center pointer-events-none text-slate-400 dark:text-slate-500">
                <Lock class="w-4 h-4" />
              </div>
              <input
                v-model="password"
                type="password"
                required
                placeholder="Masukkan password akun Anda"
                class="w-full bg-white dark:bg-[#090D14] border border-slate-300 dark:border-slate-400/[0.12] rounded-xl pl-10 pr-3.5 py-2.5 text-sm text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
              />
            </div>
          </div>

          <TurnstileWidget
            ref="turnstileRef"
            v-model="turnstileToken"
            @configured="turnstileEnabled = $event"
            @error="(msg) => { if (msg) error = msg }"
          />

          <!-- Submit Button -->
          <button
            type="submit"
            :disabled="submitting"
            class="w-full bg-blue-600 hover:bg-blue-500 disabled:opacity-60 text-white font-bold rounded-xl py-3 px-4 text-sm shadow-md shadow-blue-600/30 flex items-center justify-center gap-2 transition-all mt-2 cursor-pointer"
          >
            <span v-if="submitting">Memverifikasi...</span>
            <template v-else>
              <span>Masuk ke Akun Saya</span>
              <ArrowRight class="w-4 h-4" />
            </template>
          </button>
        </form>

        <!-- Feature pills -->
        <div class="pt-2 border-t border-slate-200 dark:border-slate-400/[0.08] grid grid-cols-2 gap-2 text-[11px] text-slate-600 dark:text-slate-400 font-medium">
          <div class="flex items-center gap-1.5">
            <ShieldCheck class="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" />
            <span>Bayar Instan QRIS & VA</span>
          </div>
          <div class="flex items-center gap-1.5">
            <Wifi class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400 shrink-0" />
            <span>Aktivasi Otomatis</span>
          </div>
        </div>
      </div>

      <!-- CS Support Help Link -->
      <div class="flex items-center justify-center px-2 text-xs text-slate-600 dark:text-slate-400">
        <a
          href="https://wa.me/6281234567890"
          target="_blank"
          class="inline-flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400 hover:text-emerald-700 dark:hover:text-emerald-300 font-semibold transition-colors"
        >
          <Headphones class="w-3.5 h-3.5" />
          <span>Hubungi CS WhatsApp</span>
        </a>
      </div>
    </div>
  </div>
</template>
