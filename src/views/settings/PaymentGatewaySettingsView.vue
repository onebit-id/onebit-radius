<script setup>
import { ref, onMounted, computed } from 'vue'
import {
  CreditCard,
  Key,
  ShieldCheck,
  CheckCircle,
  AlertTriangle,
  Copy,
  Check,
  ExternalLink,
  Eye,
  EyeOff,
  Zap,
  Radio
} from '@lucide/vue'
import { listConfigs, updateConfig } from '../../api/paymentGateways.js'
import { useAuthStore } from '../../stores/auth.js'

const auth = useAuthStore()

const loading = ref(true)
const saving = ref(false)
const error = ref(null)
const successMessage = ref(null)
const copied = ref(false)

const activeProvider = ref('tripay') // tripay, midtrans, xendit, duitku
const configs = ref([])

const showSecrets = ref({
  apiKey: false,
  privateKey: false,
  clientKey: false
})

const providerDetails = {
  tripay: {
    name: 'Tripay',
    logoText: 'TRIPAY',
    badgeClass: 'bg-emerald-950 text-emerald-300 border-emerald-800',
    description: 'Sangat direkomendasikan untuk RT/RW Net & ISP lokal. Biaya transaksi flat murah dengan dukungan QRIS instan & Virtual Account bank lengkap.',
    dashboardUrl: 'https://tripay.co.id/member/merchant',
    hasMerchantCode: true,
    hasApiKey: true,
    hasPrivateKey: true,
    hasClientKey: false,
    hasCallbackToken: false,
  },
  midtrans: {
    name: 'Midtrans',
    logoText: 'MIDTRANS',
    badgeClass: 'bg-blue-950 text-blue-300 border-blue-800',
    description: 'Payment gateway populer Indonesia dengan dukungan GoPay, ShopeePay, QRIS, BCA VA, BNI VA, BRI VA, Mandiri Bill, dan Permata VA.',
    dashboardUrl: 'https://dashboard.midtrans.com',
    hasMerchantCode: true,
    hasApiKey: true, // Server Key
    hasPrivateKey: false,
    hasClientKey: true, // Client Key
    hasCallbackToken: false,
  },
  xendit: {
    name: 'Xendit',
    logoText: 'XENDIT',
    badgeClass: 'bg-indigo-950 text-indigo-300 border-indigo-800',
    description: 'Payment gateway modern terkemuka di Asia Tenggara dengan invoice checkout page, QRIS, e-wallet, dan virtual account bank.',
    dashboardUrl: 'https://dashboard.xendit.co',
    hasMerchantCode: false,
    hasApiKey: true, // Secret API Key
    hasPrivateKey: false,
    hasClientKey: false,
    hasCallbackToken: true, // Webhook Verification Token
  },
  duitku: {
    name: 'Duitku',
    logoText: 'DUITKU',
    badgeClass: 'bg-amber-950 text-amber-300 border-amber-800',
    description: 'Payment gateway lokal Indonesia untuk virtual account multi-bank dan QRIS.',
    dashboardUrl: 'https://passport.duitku.com',
    hasMerchantCode: true,
    hasApiKey: true, // Merchant Key
    hasPrivateKey: false,
    hasClientKey: false,
    hasCallbackToken: false,
  }
}

const currentConfig = computed(() => {
  const cfg = configs.value.find((c) => c.provider === activeProvider.value)
  if (cfg) return cfg
  return {
    provider: activeProvider.value,
    isActive: false,
    isProduction: false,
    merchantCode: '',
    apiKey: '',
    privateKey: '',
    clientKey: '',
    feeBorneBy: 'customer',
    callbackToken: '',
    webhookUrl: `${window.location.origin}/api/public/webhook/${activeProvider.value}`
  }
})

async function loadConfigs() {
  loading.value = true
  error.value = null
  try {
    const data = await listConfigs()
    configs.value = data || []
  } catch (e) {
    error.value = e.message || 'Gagal memuat konfigurasi payment gateway'
  } finally {
    loading.value = false
  }
}

async function handleSave() {
  saving.value = true
  error.value = null
  successMessage.value = null
  try {
    const updated = await updateConfig(activeProvider.value, currentConfig.value)
    // Update local list
    const idx = configs.value.findIndex((c) => c.provider === activeProvider.value)
    if (idx >= 0) {
      configs.value[idx] = updated
    } else {
      configs.value.push(updated)
    }

    // If active, mark other providers inactive locally
    if (updated.isActive) {
      configs.value.forEach((c) => {
        if (c.provider !== updated.provider) c.isActive = false
      })
    }

    successMessage.value = `Pengaturan ${providerDetails[activeProvider.value].name} berhasil disimpan dan diperbarui di database!`
    setTimeout(() => (successMessage.value = null), 5000)
  } catch (e) {
    error.value = e.message || 'Gagal menyimpan pengaturan'
  } finally {
    saving.value = false
  }
}

function copyWebhookUrl() {
  const url = currentConfig.value.webhookUrl
  if (!url) return
  navigator.clipboard.writeText(url)
  copied.value = true
  setTimeout(() => (copied.value = false), 2500)
}

onMounted(loadConfigs)
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div>
      <h1 class="text-xl font-semibold text-zinc-900 tracking-tight">
        Payment Gateway
      </h1>
      <p class="text-xs text-zinc-500 mt-0.5">
        Atur API Key, Private Secret Key, mode Sandbox/Live, dan Webhook Callback untuk Tripay, Midtrans, Xendit, atau Duitku.
      </p>
    </div>

    <!-- Alert Notifications -->
    <div v-if="successMessage" class="p-3 bg-emerald-50 border border-emerald-200 text-emerald-700 rounded-lg text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0 text-emerald-600" />
      <span>{{ successMessage }}</span>
    </div>
    <div v-if="error" class="p-3 bg-rose-50 border border-rose-200 text-rose-700 rounded-lg text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0 text-rose-600" />
      <span>{{ error }}</span>
    </div>

    <!-- Provider Selection Tabs -->
    <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
      <button
        v-for="(info, key) in providerDetails"
        :key="key"
        @click="activeProvider = key"
        class="p-3.5 rounded-lg border text-left transition-colors relative overflow-hidden cursor-pointer"
        :class="activeProvider === key ? 'bg-white border-zinc-900 dark:border-zinc-100 ring-1 ring-zinc-900 dark:ring-zinc-100' : 'bg-white border-zinc-200 hover:border-zinc-300 hover:bg-zinc-50'"
      >
        <div class="flex items-center justify-between mb-1.5">
          <span class="font-semibold text-xs text-zinc-900 tracking-wider font-mono">{{ info.name }}</span>
          <span
            v-if="configs.find(c => c.provider === key)?.isActive"
            class="px-1.5 py-0.5 rounded-full text-[10px] font-medium bg-emerald-500/10 border border-emerald-500/20 text-emerald-700 flex items-center gap-1"
          >
            <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>
            Aktif
          </span>
        </div>
        <p class="text-[11px] text-zinc-500 line-clamp-2">
          {{ key === 'tripay' ? 'QRIS & Multi VA Flat' : key === 'midtrans' ? 'Snap & E-Wallet' : key === 'xendit' ? 'Invoice URL' : 'VA Multi Bank' }}
        </p>
      </button>
    </div>

    <!-- Active Provider Configuration Form Card -->
    <div class="bg-white rounded-lg border border-zinc-200 p-5 space-y-5">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-slate-200 pb-5">
        <div>
          <div class="flex items-center gap-3">
            <h2 class="text-lg font-bold text-slate-900 tracking-tight">
              Konfigurasi {{ providerDetails[activeProvider].name }}
            </h2>
            <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold border" :class="providerDetails[activeProvider].badgeClass">
              {{ providerDetails[activeProvider].logoText }}
            </span>
          </div>
          <p class="text-xs text-slate-500 mt-1 max-w-2xl">
            {{ providerDetails[activeProvider].description }}
          </p>
        </div>

        <a
          :href="providerDetails[activeProvider].dashboardUrl"
          target="_blank"
          rel="noopener"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold text-blue-700 bg-sky-50 border border-blue-200 hover:bg-sky-100 transition-colors shrink-0"
        >
          <span>Buka Dashboard {{ providerDetails[activeProvider].name }}</span>
          <ExternalLink class="w-3.5 h-3.5" />
        </a>
      </div>

      <!-- Settings Form -->
      <form @submit.prevent="handleSave" class="space-y-6">
        <!-- Switches: Active & Mode -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 bg-slate-50 p-4 rounded-xl border border-slate-200">
          <!-- Active Toggle -->
          <div class="flex items-center justify-between">
            <div>
              <label class="font-bold text-sm text-slate-800 block">Status Provider</label>
              <span class="text-xs text-slate-500 block">Jadikan provider aktif untuk memproses pembayaran customer</span>
            </div>
            <label class="relative inline-flex items-center cursor-pointer">
              <input type="checkbox" v-model="currentConfig.isActive" class="sr-only peer" />
              <div class="w-11 h-6 bg-slate-300 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-slate-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-emerald-600"></div>
            </label>
          </div>

          <!-- Environment Mode Toggle -->
          <div class="flex items-center justify-between border-t sm:border-t-0 sm:border-l border-slate-200 pt-3 sm:pt-0 sm:pl-4">
            <div>
              <label class="font-bold text-sm text-slate-800 block">Mode Environment</label>
              <span class="text-xs text-slate-500 block">
                {{ currentConfig.isProduction ? '🟢 Production (Uang Riil)' : '🔴 Sandbox (Akun Testing)' }}
              </span>
            </div>
            <label class="relative inline-flex items-center cursor-pointer">
              <input type="checkbox" v-model="currentConfig.isProduction" class="sr-only peer" />
              <div class="w-11 h-6 bg-rose-200 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-slate-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-emerald-600"></div>
            </label>
          </div>
        </div>

        <!-- API Credentials Inputs -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-sm">
          <!-- Merchant Code -->
          <div v-if="providerDetails[activeProvider].hasMerchantCode" class="space-y-1">
            <label class="block text-xs font-semibold text-slate-700">
              Kode Merchant (Merchant Code)
            </label>
            <input
              v-model="currentConfig.merchantCode"
              type="text"
              placeholder="Contoh: T12345 atau D12345"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder-slate-400 font-mono text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
          </div>

          <!-- Fee Surcharge Policy -->
          <div class="space-y-1">
            <label class="block text-xs font-semibold text-slate-700">
              Pembebanan Biaya Admin (Fee QRIS/VA)
            </label>
            <select
              v-model="currentConfig.feeBorneBy"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            >
              <option value="customer">Dibebankan ke Pelanggan (Ditambahkan ke total tagihan)</option>
              <option value="merchant">Ditanggung Merchant (Pelanggan bayar flat, fee dipotong omzet)</option>
            </select>
          </div>

          <!-- API Key / Server Key -->
          <div v-if="providerDetails[activeProvider].hasApiKey" class="sm:col-span-2 space-y-1">
            <div class="flex items-center justify-between">
              <label class="block text-xs font-semibold text-slate-700">
                {{ activeProvider === 'midtrans' ? 'Server Key' : 'API Key' }}
              </label>
              <button
                type="button"
                @click="showSecrets.apiKey = !showSecrets.apiKey"
                class="text-xs text-blue-600 hover:text-blue-700 flex items-center gap-1 font-medium"
              >
                <component :is="showSecrets.apiKey ? EyeOff : Eye" class="w-3.5 h-3.5" />
                <span>{{ showSecrets.apiKey ? 'Sembunyikan' : 'Tampilkan' }}</span>
              </button>
            </div>
            <input
              v-model="currentConfig.apiKey"
              :type="showSecrets.apiKey ? 'text' : 'password'"
              placeholder="Masukkan API Key / Server Key"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder-slate-400 font-mono text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
            <p v-if="activeProvider === 'tripay'" class="text-[11px] text-slate-500 mt-1">
              <span class="text-blue-600 font-bold">Tips Tripay:</span>
              Jika Mode Environment <strong>Sandbox</strong>, gunakan API Key Sandbox (awalan <code class="text-blue-700 font-bold">DEV-...</code>). Jika <strong>Production</strong>, gunakan API Key Live. Jangan sampai tertukar atau muncul error <em>Invalid API Key</em>.
            </p>
          </div>

          <!-- Private Key / Secret Key -->
          <div v-if="providerDetails[activeProvider].hasPrivateKey" class="sm:col-span-2 space-y-1">
            <div class="flex items-center justify-between">
              <label class="block text-xs font-semibold text-slate-700">
                Private Key (Secret Key)
              </label>
              <button
                type="button"
                @click="showSecrets.privateKey = !showSecrets.privateKey"
                class="text-xs text-blue-600 hover:text-blue-700 flex items-center gap-1 font-medium"
              >
                <component :is="showSecrets.privateKey ? EyeOff : Eye" class="w-3.5 h-3.5" />
                <span>{{ showSecrets.privateKey ? 'Sembunyikan' : 'Tampilkan' }}</span>
              </button>
            </div>
            <input
              v-model="currentConfig.privateKey"
              :type="showSecrets.privateKey ? 'text' : 'password'"
              placeholder="Masukkan Private Key untuk validasi signature webhook"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder-slate-400 font-mono text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
          </div>

          <!-- Client Key (Midtrans) -->
          <div v-if="providerDetails[activeProvider].hasClientKey" class="sm:col-span-2 space-y-1">
            <label class="block text-xs font-semibold text-slate-700">
              Client Key
            </label>
            <input
              v-model="currentConfig.clientKey"
              type="text"
              placeholder="Contoh: SB-Mid-client-xxxx atau Mid-client-xxxx"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder-slate-400 font-mono text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
          </div>

          <!-- Callback Token (Xendit) -->
          <div v-if="providerDetails[activeProvider].hasCallbackToken" class="sm:col-span-2 space-y-1">
            <label class="block text-xs font-semibold text-slate-700">
              Webhook Callback Verification Token
            </label>
            <input
              v-model="currentConfig.callbackToken"
              type="text"
              placeholder="Salin Webhook Verification Token dari dashboard Xendit"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-slate-900 placeholder-slate-400 font-mono text-xs outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 transition-all"
            />
          </div>
        </div>

        <!-- Webhook Callback URL Box -->
        <div class="bg-slate-50 border border-slate-200 rounded-xl p-4 space-y-2">
          <div class="flex items-center justify-between">
            <label class="text-xs font-semibold text-slate-800 flex items-center gap-1.5">
              <Zap class="w-4 h-4 text-blue-600" />
              Webhook Callback URL (Salin ke Dashboard {{ providerDetails[activeProvider].name }})
            </label>
            <span class="text-[10px] text-slate-500">Endpoint Publik Otomatis</span>
          </div>

          <div class="flex items-center gap-2">
            <input
              type="text"
              readonly
              :value="currentConfig.webhookUrl"
              class="w-full bg-white border border-slate-300 rounded-lg px-3 py-2 text-xs font-mono text-blue-700 select-all focus:outline-none"
            />
            <button
              type="button"
              @click="copyWebhookUrl"
              class="flex items-center gap-1.5 px-3 py-2 bg-white hover:bg-slate-100 text-slate-700 text-xs font-semibold border border-slate-200 rounded-lg transition-colors shrink-0"
            >
              <component :is="copied ? Check : Copy" class="w-3.5 h-3.5" :class="copied ? 'text-emerald-600' : ''" />
              <span>{{ copied ? 'Tersalin!' : 'Salin URL' }}</span>
            </button>
          </div>
          <p class="text-[11px] text-slate-500">
            Setiap ada pembayaran masuk, {{ providerDetails[activeProvider].name }} akan memanggil URL ini untuk otomatis mengubah status tagihan menjadi <strong>LUNAS</strong> dan membuka isolir router detik itu juga.
          </p>
        </div>

        <!-- Save Button -->
        <div class="flex items-center justify-end pt-3 border-t border-slate-200">
          <button
            type="submit"
            :disabled="saving"
            class="px-5 py-2.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-bold text-sm transition-all shadow-md shadow-blue-600/25 disabled:opacity-50 flex items-center gap-2"
          >
            <ShieldCheck class="w-4 h-4" />
            <span>{{ saving ? 'Menyimpan...' : 'Simpan Pengaturan Gateway' }}</span>
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
