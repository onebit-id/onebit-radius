<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import {
  Sun,
  Moon,
  Menu,
  X,
  ArrowRight,
  MessageCircle,
  Check,
  ChevronDown,
  AlertTriangle,
  Clock,
  Users,
  Network,
  ShieldAlert,
  Ticket,
  Receipt,
  CreditCard,
  Activity,
  Router,
  Star,
  Mail,
  Phone,
  Globe,
} from '@lucide/vue'
import { useThemeStore } from '../../stores/theme.js'
import DashboardMockup from '../../components/landing/DashboardMockup.vue'

const themeStore = useThemeStore()

// Dark-First on the public landing page, with persistent toggle synced to localStorage
const isDark = ref(true)

function initLandingTheme() {
  if (typeof window === 'undefined') return
  const saved = localStorage.getItem('onebit_landing_theme')
  if (saved === 'light') {
    isDark.value = false
  } else {
    isDark.value = true
  }
}

function toggleTheme() {
  isDark.value = !isDark.value
  if (typeof window !== 'undefined') {
    localStorage.setItem('onebit_landing_theme', isDark.value ? 'dark' : 'light')
  }
  themeStore.setTheme(isDark.value ? 'dark' : 'light')
}

const mobileOpen = ref(false)
const isAnnual = ref(false)
const openFaq = ref(0)

const WA_URL = 'https://wa.me/6283194047621?text=Halo%20Onebit%2C%20saya%20ingin%20konsultasi%20Onebit%20RADIUS'

const navLinks = [
  { href: '#fitur', label: 'Fitur' },
  { href: '#cara-kerja', label: 'Cara Kerja' },
  { href: '#integrasi', label: 'Integrasi' },
  { href: '#harga', label: 'Harga' },
  { href: '#faq', label: 'FAQ' },
]

function scrollToSection(href) {
  mobileOpen.value = false
  if (typeof document === 'undefined') return
  const el = document.querySelector(href)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}

const compatPartners = [
  'MikroTik RouterOS',
  'Xendit',
  'Midtrans',
  'Tripay',
  'Duitku',
  'WhatsApp',
]

const statsMetrics = [
  {
    value: '4 Payment Gateway',
    desc: 'Xendit, Midtrans, Tripay & Duitku Siap Pakai',
  },
  {
    value: '1-Klik Migrasi',
    desc: 'Import Langsung PPP Secret MikroTik .rsc',
  },
  {
    value: '100% Otomatis',
    desc: 'Webhook Lunas → Isolir Router Terbuka Seketika',
  },
  {
    value: 'Multi-Tenant & RBAC',
    desc: '4 Level Akses: Superadmin, Admin, Operator, Viewer',
  },
]

const marqueeItems = [
  'MikroTik RouterOS',
  'PPPoE Server',
  'Hotspot Voucher A4',
  'Xendit',
  'Midtrans',
  'Tripay',
  'Duitku',
  'Auto-Isolir Firewall',
  'IP Pool CIDR',
  'PPN 11%',
]

const problems = [
  {
    icon: AlertTriangle,
    title: 'Setup & Migrasi MikroTik yang Repot',
    desc: 'Konfigurasi RADIUS Client, PPPoE Server, IP Pool, hingga input ulang ratusan PPP Secret satu per satu sering memakan waktu berhari-hari dan rawan salah ketik.',
  },
  {
    icon: Clock,
    title: 'Tagih, Cek Mutasi & Isolir Masih Manual',
    desc: 'Admin harus cek mutasi bank satu per satu, kirim pesan tagihan manual, lalu buka-tutup isolir di Winbox setiap kali ada pelanggan telat atau baru bayar.',
  },
  {
    icon: Users,
    title: 'Sulit Memisahkan Operasional Cabang & Staf',
    desc: 'Saat jaringan berkembang ke beberapa area atau mitra RT/RW Net, semua staf memakai akun Winbox yang sama tanpa pembagian hak akses maupun isolasi data.',
  },
]

const features = [
  {
    icon: Network,
    tag: 'Import .rsc & IP Pool',
    title: 'PPPoE, IP Pool & Import .rsc MikroTik',
    desc: 'Kelola paket & pelanggan PPPoE terpusat, atur IP Pool otomatis dari subnet CIDR, serta import massal pelanggan dari file .rsc MikroTik tanpa duplikat.',
  },
  {
    icon: ShieldAlert,
    tag: 'Otomasi MikroTik',
    title: 'Auto-Configure & Auto-Isolir Firewall',
    desc: 'Konfigurasi RADIUS Client & PPPoE Server MikroTik otomatis via API 8728, lengkap dengan Grace Period, IP Pool khusus isolir, dan otomasi firewall redirect portal.',
  },
  {
    icon: Ticket,
    tag: 'Batch & Cetak A4',
    title: 'Hotspot Voucher & Cetak Lembaran A4',
    desc: 'Generate batch voucher massal (custom panjang, prefix, mode 1/2 kolom), pantau status NEW/ACTIVE/EXPIRED, dan cetak ke template A4 siap gunting.',
  },
  {
    icon: Receipt,
    tag: 'Kasir & PPN 11%',
    title: 'Billing, Kasir, PPN 11% & WhatsApp',
    desc: 'Siklus tagihan bulanan tanggal 1–28, dukungan PPN 11%, mode Kasir & cetak struk, serta tombol Kirim Invoice via WhatsApp langsung ke pelanggan.',
  },
  {
    icon: CreditCard,
    tag: 'Auto-Buka Isolir',
    title: '4 Payment Gateway & Webhook Real-Time',
    desc: 'Integrasi Xendit, Midtrans, Tripay, dan Duitku (QRIS, VA, e-Wallet). Webhook otomatis melunasi invoice dan langsung membuka isolir router.',
  },
  {
    icon: Activity,
    tag: 'Live Monitor & RBAC',
    title: 'Live Sesi RADIUS, Multi-Tenant & RBAC',
    desc: 'Pantau sesi online live (Auto-Refresh, IP/MAC, Rx/Tx), pisahkan cabang via Multi-Tenant dengan 4 role (Superadmin, Tenant Admin, Operator, Viewer).',
  },
]

const steps = [
  {
    num: '01',
    title: 'Hubungkan MikroTik via Auto-Configure',
    desc: 'Masukkan IP/VPN router dan kredensial API 8728. Onebit RADIUS otomatis menyiapkan RADIUS Client, PPPoE Server, dan rule firewall isolir di MikroTik Anda.',
  },
  {
    num: '02',
    title: 'Import Pelanggan .rsc & Buat Paket',
    desc: 'Unggah file export .rsc dari MikroTik untuk memindahkan ratusan PPP Secret sekaligus tanpa duplikat, atur IP Pool CIDR, dan tentukan siklus tagihan.',
  },
  {
    num: '03',
    title: 'Aktifkan Payment Gateway & Auto-Isolir',
    desc: 'Sambungkan Xendit, Midtrans, Tripay, atau Duitku. Saat pelanggan membayar via QRIS/VA, invoice lunas otomatis dan isolir router langsung terbuka.',
  },
]

const integrations = [
  {
    icon: Router,
    name: 'MikroTik RouterOS (API 8728)',
    badge: 'Terintegrasi',
    desc: 'Auto-Configure RADIUS, PPPoE Server, CoA kick sesi, IP Pool CIDR, dan firewall redirect isolir otomatis.',
  },
  {
    icon: CreditCard,
    name: 'Xendit',
    badge: 'Siap Pakai',
    desc: 'Pembayaran QRIS, Virtual Account bank besar, dan e-Wallet dengan webhook real-time untuk pelunasan otomatis.',
  },
  {
    icon: CreditCard,
    name: 'Midtrans',
    badge: 'Siap Pakai',
    desc: 'Snap & Core API siap pakai untuk menerima GoPay, QRIS, VA, dan gerai retail dengan verifikasi instan.',
  },
  {
    icon: CreditCard,
    name: 'Tripay',
    badge: 'Siap Pakai',
    desc: 'Gateway favorit ISP & RT/RW Net dengan biaya admin kompetitif dan callback status pembayaran otomatis.',
  },
  {
    icon: CreditCard,
    name: 'Duitku',
    badge: 'Siap Pakai',
    desc: 'Mendukung berbagai kanal pembayaran lokal Indonesia lengkap dengan opsi pembebanan biaya ke pelanggan.',
  },
  {
    icon: MessageCircle,
    name: 'WhatsApp Invoice & Struk',
    badge: 'Terintegrasi',
    desc: 'Kirim link invoice, detail tagihan PPN 11%, hingga struk kasir langsung ke WhatsApp pelanggan dalam 1 klik.',
  },
]

const pricingPlans = computed(() => [
  {
    name: 'Starter',
    subtitle: 'RT/RW Net Pemula',
    monthly: 'Rp99.000',
    annual: 'Rp79.000',
    period: '/bln',
    popular: false,
    ctaLabel: 'Mulai Trial 14 Hari',
    ctaHref: WA_URL,
    features: [
      'Hingga 2 Router MikroTik',
      '300 User Aktif',
      'PPPoE + Import .rsc + IP Pool',
      'Hotspot Voucher & Cetak A4',
      'Billing PPN 11% & Auto-Isolir',
      '4 Payment Gateway',
      '1 Tenant (hingga 3 Staf)',
      'Support WA / Ticket',
    ],
  },
  {
    name: 'Pro',
    subtitle: 'ISP Berkembang & Multi-Area',
    monthly: 'Rp249.000',
    annual: 'Rp199.000',
    period: '/bln',
    popular: true,
    ctaLabel: 'Pilih Paket Pro →',
    ctaHref: WA_URL,
    features: [
      'Hingga 10 Router MikroTik',
      '1.500 User Aktif',
      'Semua fitur Starter',
      'Hingga 5 Tenant / Cabang',
      'Unlimited Staf RBAC',
      'Cloud Priority + Priority Support',
    ],
  },
  {
    name: 'Enterprise',
    subtitle: 'ISP Skala Besar & Multi-Tenant',
    monthly: 'Custom',
    annual: 'Custom',
    period: '',
    customNote: 'mulai Rp750rb/bln',
    popular: false,
    ctaLabel: 'Hubungi Tim Sales',
    ctaHref: WA_URL,
    features: [
      'Unlimited Router NAS & User Aktif',
      'Unlimited Multi-Tenant + Custom Domain',
      'Dedicated / Self-Hosted Deployment',
      'SLA 99.9% + Support NOC Onebit',
    ],
  },
])

const testimonials = [
  {
    quote:
      'Pindah dari Winbox manual ke Onebit RADIUS benar-benar hemat waktu. Upload file .rsc 400 pelanggan langsung rapi tanpa duplikat, dan begitu pelanggan bayar QRIS Xendit, isolirnya terbuka sendiri dalam hitungan detik.',
    name: 'Rizky Pratama',
    role: 'Owner, Nusantara Net (RT/RW Net Jawa Barat)',
  },
  {
    quote:
      'Fitur Auto-Configure API 8728 sangat membantu tim lapangan kami. Cabang baru tinggal colok MikroTik, sambungkan ke panel, lalu operator cukup pakai akun RBAC tanpa perlu pegang akses Superadmin.',
    name: 'Hendra Wijaya',
    role: 'Network Manager, Bintang Fiber ISP',
  },
  {
    quote:
      'Cetak voucher hotspot ke lembaran A4 siap gunting jadi jauh lebih cepat, ditambah kami bisa pantau sesi online live dan trafik Rx/Tx pelanggan PPPoE langsung dari satu dashboard.',
    name: 'Dimas Saputra',
    role: 'Pengelola, Mitra WiFi Nusantara',
  },
]

const faqs = [
  {
    q: 'Apakah saya harus input ulang ratusan pelanggan PPPoE satu per satu saat migrasi?',
    a: 'Tidak perlu. Anda cukup mengekspor PPP Secret dari MikroTik menjadi file .rsc, lalu mengunggahnya ke menu Import .rsc di Onebit RADIUS. Sistem akan membaca profil, username, password, dan mencegah duplikasi secara otomatis.',
  },
  {
    q: 'Payment gateway apa saja yang didukung dan bagaimana pengaturan biaya adminnya?',
    a: 'Onebit RADIUS sudah terintegrasi langsung dengan 4 payment gateway populer: Xendit, Midtrans, Tripay, dan Duitku (mendukung QRIS, Virtual Account, dan e-Wallet). Anda dapat mengatur kredensial per tenant dan menentukan skema biaya admin sesuai kebijakan ISP Anda.',
  },
  {
    q: 'Bagaimana cara kerja Auto-Isolir dan Grace Period di MikroTik?',
    a: 'Ketika invoice melewati tanggal jatuh tempo dan masa Grace Period berakhir, sistem otomatis memindahkan pelanggan ke IP Pool khusus isolir atau profil isolir serta mengarahkan akses mereka ke halaman informasi tagihan via firewall MikroTik. Begitu pembayaran diterima (kasir atau webhook gateway), isolir langsung dibuka seketika.',
  },
  {
    q: 'Apakah satu sistem bisa digunakan untuk beberapa cabang atau mitra (Multi-Tenant)?',
    a: 'Ya. Onebit RADIUS mendukung arsitektur Multi-Tenant untuk memisahkan data router, pelanggan, invoice, dan payment gateway per cabang/mitra. Tersedia 4 level akses RBAC: Superadmin, Tenant Admin, Operator, dan Viewer.',
  },
  {
    q: 'Apakah tersedia opsi Dedicated Server atau Self-Hosted untuk ISP skala besar?',
    a: 'Tersedia pada paket Enterprise. Tim NOC Onebit dapat membantu deployment di server dedicated atau infrastruktur on-premise/cloud milik ISP Anda lengkap dengan custom domain dan SLA 99.9%.',
  },
]

let observer = null

onMounted(() => {
  initLandingTheme()
  if (typeof window !== 'undefined' && 'IntersectionObserver' in window) {
    observer = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            entry.target.classList.add('lp-visible')
            observer.unobserve(entry.target)
          }
        })
      },
      { threshold: 0.1, rootMargin: '0px 0px -40px 0px' }
    )
    document.querySelectorAll('.lp-reveal').forEach((el) => observer.observe(el))
  } else if (typeof document !== 'undefined') {
    document.querySelectorAll('.lp-reveal').forEach((el) => el.classList.add('lp-visible'))
  }
})

onBeforeUnmount(() => {
  if (observer) {
    observer.disconnect()
    observer = null
  }
})
</script>

<template>
  <div
    class="lp-page min-h-screen w-full overflow-x-hidden font-sans antialiased transition-colors duration-300"
    :class="isDark ? 'lp-dark' : 'lp-light'"
  >
    <!-- 1. STICKY NAVBAR (Blurred Backdrop) -->
    <header class="lp-navbar sticky top-0 z-50 border-b backdrop-blur-xl transition-colors duration-300">
      <div class="mx-auto flex max-w-7xl items-center justify-between px-4 py-3.5 sm:px-6 lg:px-8">
        <!-- Left: Logo ONEBIT + pill RADIUS -->
        <a href="#top" class="flex items-center gap-2.5 focus:outline-none">
          <img
            :src="isDark ? '/onebit-logo-white.png' : '/onebit-logo-dark.png'"
            alt="Onebit Digital Service"
            class="h-7 w-auto object-contain sm:h-8"
          />
          <span class="lp-badge-pill rounded-full px-2.5 py-0.5 text-[10px] font-bold tracking-wider uppercase">
            RADIUS
          </span>
        </a>

        <!-- Center: Nav Links -->
        <nav class="hidden items-center gap-7 lg:flex">
          <a
            v-for="link in navLinks"
            :key="link.href"
            :href="link.href"
            @click.prevent="scrollToSection(link.href)"
            class="lp-nav-link text-sm font-medium transition-colors"
          >
            {{ link.label }}
          </a>
        </nav>

        <!-- Right: Theme Toggle + Login Admin + Coba Gratis -->
        <div class="hidden items-center gap-3 lg:flex">
          <button
            type="button"
            @click="toggleTheme"
            :aria-label="isDark ? 'Aktifkan Light Mode' : 'Aktifkan Dark Mode'"
            class="lp-icon-btn flex h-9 w-9 items-center justify-center rounded-md border transition-colors"
          >
            <Sun v-if="isDark" class="h-4 w-4 text-[#009CDC]" />
            <Moon v-else class="h-4 w-4 text-[#0060B6]" />
          </button>

          <router-link
            to="/login"
            class="lp-btn-outline inline-flex items-center justify-center rounded-md border px-4 py-2 text-sm font-medium transition-colors"
          >
            Login Admin
          </router-link>

          <a
            href="#harga"
            @click.prevent="scrollToSection('#harga')"
            class="lp-btn-primary inline-flex items-center gap-1.5 rounded-md px-4 py-2 text-sm font-medium text-white transition-colors"
          >
            Coba Gratis →
          </a>
        </div>

        <!-- Mobile Controls -->
        <div class="flex items-center gap-2 lg:hidden">
          <button
            type="button"
            @click="toggleTheme"
            :aria-label="isDark ? 'Aktifkan Light Mode' : 'Aktifkan Dark Mode'"
            class="lp-icon-btn flex h-9 w-9 items-center justify-center rounded-xl border"
          >
            <Sun v-if="isDark" class="h-4 w-4 text-[#5BCFEF]" />
            <Moon v-else class="h-4 w-4 text-[#0060B6]" />
          </button>

          <button
            type="button"
            @click="mobileOpen = !mobileOpen"
            aria-label="Toggle Menu"
            class="lp-icon-btn flex h-9 w-9 items-center justify-center rounded-xl border"
          >
            <X v-if="mobileOpen" class="h-5 w-5" />
            <Menu v-else class="h-5 w-5" />
          </button>
        </div>
      </div>

      <!-- Mobile Drawer -->
      <div
        v-if="mobileOpen"
        class="lp-mobile-drawer border-t px-4 py-5 backdrop-blur-xl lg:hidden"
      >
        <div class="flex flex-col space-y-3">
          <a
            v-for="link in navLinks"
            :key="link.href"
            :href="link.href"
            @click.prevent="scrollToSection(link.href)"
            class="lp-nav-link rounded-xl px-3 py-2 text-sm font-medium"
          >
            {{ link.label }}
          </a>
          <div class="grid grid-cols-2 gap-3 pt-3">
            <router-link
              to="/login"
              @click="mobileOpen = false"
              class="lp-btn-outline inline-flex items-center justify-center rounded-md border px-4 py-2.5 text-sm font-medium"
            >
              Login Admin
            </router-link>
            <a
              href="#harga"
              @click.prevent="scrollToSection('#harga')"
              class="lp-btn-primary inline-flex items-center justify-center rounded-md px-4 py-2.5 text-sm font-medium text-white"
            >
              Coba Gratis →
            </a>
          </div>
        </div>
      </div>
    </header>

    <!-- 2. HERO SECTION + INTERACTIVE DASHBOARD MOCKUP -->
    <section id="top" class="lp-section-main relative overflow-hidden pb-20 pt-14 sm:pt-20 lg:pb-28 lg:pt-24">
      <div class="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="mx-auto max-w-4xl text-center">
          <!-- H1 -->
          <h1 class="font-display lp-reveal text-3xl font-bold leading-tight tracking-tight sm:text-5xl lg:text-[3.4rem] lg:leading-[1.12]">
            Kelola MikroTik, Voucher &amp; Tagihan ISP Otomatis dengan
            <span class="lp-accent-text">Onebit RADIUS</span>
          </h1>

          <!-- Subheadline -->
          <p class="lp-text-muted lp-reveal mx-auto mt-6 max-w-3xl text-base leading-relaxed sm:text-lg">
            Satu dashboard terpusat untuk PPPoE, Hotspot Voucher, billing PPN 11%, pembayaran QRIS/VA otomatis, hingga auto-isolir firewall MikroTik. Migrasi ratusan pelanggan cukup unggah file <code class="lp-inline-code rounded px-1.5 py-0.5 text-xs font-semibold">.rsc</code> — langsung jalan dalam hitungan menit.
          </p>

          <!-- Dual CTA -->
          <div class="lp-reveal mt-8 flex flex-col items-center justify-center gap-3.5 sm:flex-row">
            <a
              href="#harga"
              @click.prevent="scrollToSection('#harga')"
              class="lp-btn-primary inline-flex w-full items-center justify-center gap-2 rounded-md px-7 py-3.5 text-sm font-medium text-white transition-colors sm:w-auto sm:text-base"
            >
              Coba Gratis 14 Hari →
            </a>
            <a
              :href="WA_URL"
              target="_blank"
              rel="noopener noreferrer"
              class="lp-btn-outline inline-flex w-full items-center justify-center gap-2 rounded-md border px-7 py-3.5 text-sm font-medium transition-colors sm:w-auto sm:text-base"
            >
              <MessageCircle class="h-4 w-4 text-[#10B981]" />
              Konsultasi via WhatsApp
            </a>
          </div>

          <!-- Compatibility Bar -->
          <div class="lp-reveal mt-10 flex flex-col items-center gap-3">
            <span class="lp-text-muted text-xs font-medium">
              Terintegrasi langsung dengan
            </span>
            <div class="flex flex-wrap items-center justify-center gap-x-3 gap-y-2 text-xs font-semibold sm:text-sm">
              <template v-for="(partner, idx) in compatPartners" :key="partner">
                <span class="lp-compat-item">{{ partner }}</span>
                <span v-if="idx < compatPartners.length - 1" class="lp-text-muted opacity-40">·</span>
              </template>
            </div>
          </div>
        </div>

        <!-- macOS Dashboard Mockup -->
        <div class="lp-reveal mt-12 sm:mt-14">
          <DashboardMockup :is-dark="isDark" />
        </div>
      </div>
    </section>

    <!-- 3. STATS & ECOSYSTEM MARQUEE -->
    <section class="lp-section-alt border-y py-14 sm:py-16">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
          <div
            v-for="stat in statsMetrics"
            :key="stat.value"
            class="lp-card lp-reveal p-6 text-center sm:text-left"
          >
            <div class="font-display lp-accent-text text-xl font-semibold tabular-nums sm:text-2xl">
              {{ stat.value }}
            </div>
            <p class="lp-text-muted mt-2 text-sm leading-relaxed">
              {{ stat.desc }}
            </p>
          </div>
        </div>

        <!-- Infinite Horizontal Marquee -->
        <div class="lp-marquee-wrapper relative mt-12 overflow-hidden py-2">
          <div class="lp-marquee-track flex w-max items-center gap-4">
            <div
              v-for="(item, idx) in [...marqueeItems, ...marqueeItems]"
              :key="idx"
              class="lp-marquee-pill inline-flex shrink-0 items-center gap-2 rounded-full border px-4 py-2 text-xs font-semibold sm:text-sm"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-[#009CDC]" />
              <span>{{ item }}</span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 4. THE PROBLEM (3 Kartu) -->
    <section class="lp-section-main py-20 lg:py-24">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Masalah di lapangan
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Operasional ISP Sering Terhambat Hal Teknis &amp; Manual
          </h2>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 md:grid-cols-3">
          <article
            v-for="problem in problems"
            :key="problem.title"
            class="lp-card lp-reveal p-7"
          >
            <div class="lp-icon-box-warn mb-5 inline-flex h-11 w-11 items-center justify-center rounded-lg">
              <component :is="problem.icon" class="h-5 w-5 text-amber-400" />
            </div>
            <h3 class="font-display text-lg font-semibold">
              {{ problem.title }}
            </h3>
            <p class="lp-text-muted mt-3 text-sm leading-relaxed">
              {{ problem.desc }}
            </p>
          </article>
        </div>
      </div>
    </section>

    <!-- 5. FEATURES (Grid 3x2 — 6 Kartu Fitur Nyata) -->
    <section id="fitur" class="lp-section-alt relative overflow-hidden border-y py-20 lg:py-24">
      <div class="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Fitur unggulan
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Dibangun Khusus untuk Operasional ISP &amp; RT/RW Net
          </h2>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
          <article
            v-for="feat in features"
            :key="feat.title"
            class="lp-card lp-reveal flex flex-col justify-between p-7"
          >
            <div>
              <div class="mb-5 flex items-center justify-between gap-3">
                <div class="lp-icon-box inline-flex h-11 w-11 items-center justify-center rounded-lg">
                  <component :is="feat.icon" class="h-5 w-5 text-[#009CDC]" />
                </div>
                <span class="lp-feature-tag rounded-full px-3 py-1 text-[11px] font-medium">
                  {{ feat.tag }}
                </span>
              </div>
              <h3 class="font-display text-lg font-semibold">
                {{ feat.title }}
              </h3>
              <p class="lp-text-muted mt-3 text-sm leading-relaxed">
                {{ feat.desc }}
              </p>
            </div>
          </article>
        </div>
      </div>
    </section>

    <!-- 6. HOW IT WORKS (3 Langkah) -->
    <section id="cara-kerja" class="lp-section-main py-20 lg:py-24">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Cara kerja
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Migrasi &amp; Siap Jalan dalam 3 Langkah Praktis
          </h2>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 md:grid-cols-3">
          <div
            v-for="step in steps"
            :key="step.num"
            class="lp-card lp-reveal relative p-7"
          >
            <div class="lp-step-badge font-display mb-5 inline-flex h-10 w-10 items-center justify-center rounded-lg text-sm font-semibold tabular-nums">
              {{ step.num }}
            </div>
            <h3 class="font-display text-lg font-semibold">
              {{ step.title }}
            </h3>
            <p class="lp-text-muted mt-3 text-sm leading-relaxed">
              {{ step.desc }}
            </p>
          </div>
        </div>
      </div>
    </section>

    <!-- 7. INTEGRATIONS (Grid 3x2) -->
    <section id="integrasi" class="lp-section-alt border-y py-20 lg:py-24">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Integrasi
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Langsung Terhubung dengan Gateway Pembayaran &amp; Router Anda
          </h2>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
          <div
            v-for="item in integrations"
            :key="item.name"
            class="lp-card lp-reveal p-7"
          >
            <div class="flex items-start justify-between gap-3">
              <div class="lp-icon-box inline-flex h-10 w-10 items-center justify-center rounded-lg">
                <component :is="item.icon" class="h-5 w-5 text-[#009CDC]" />
              </div>
              <span class="inline-flex items-center rounded-full bg-emerald-500/10 px-2.5 py-0.5 text-xs font-medium text-emerald-500">
                {{ item.badge }}
              </span>
            </div>
            <h3 class="font-display mt-5 text-lg font-semibold">
              {{ item.name }}
            </h3>
            <p class="lp-text-muted mt-2.5 text-sm leading-relaxed">
              {{ item.desc }}
            </p>
          </div>
        </div>
      </div>
    </section>

    <!-- 8. PRICING (3 Tier + Toggle Bulanan / Tahunan Hemat 20%) -->
    <section id="harga" class="lp-section-main relative overflow-hidden py-20 lg:py-24">
      <div class="relative mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Harga paket
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Harga Transparan, Tumbuh Sesuai Skala Jaringan
          </h2>

          <!-- Interactive Switch: Bulanan <-> Tahunan + Hemat 20% -->
          <div class="mt-8 inline-flex items-center gap-2 rounded-lg border border-[var(--lp-border)] bg-[var(--lp-surface)] p-1">
            <button
              type="button"
              @click="isAnnual = false"
              class="rounded-md px-4 py-2 text-sm font-medium transition-colors"
              :class="!isAnnual ? 'lp-btn-primary text-white' : 'lp-text-muted'"
            >
              Bulanan
            </button>
            <button
              type="button"
              @click="isAnnual = true"
              class="inline-flex items-center gap-2 rounded-md px-4 py-2 text-sm font-medium transition-colors"
              :class="isAnnual ? 'lp-btn-primary text-white' : 'lp-text-muted'"
            >
              <span>Tahunan</span>
              <span class="rounded-full bg-[#10B981] px-2 py-0.5 text-[10px] font-semibold text-white">
                Hemat 20%
              </span>
            </button>
          </div>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 lg:grid-cols-3 lg:items-stretch">
          <div
            v-for="plan in pricingPlans"
            :key="plan.name"
            class="lp-card lp-reveal relative flex flex-col justify-between p-8"
            :class="plan.popular ? 'lp-card-popular' : ''"
          >
            <div>
              <div class="flex items-center justify-between gap-2">
                <div>
                  <h3 class="font-display text-xl font-semibold">
                    {{ plan.name }}
                  </h3>
                  <p class="lp-text-muted mt-0.5 text-xs font-medium">
                    {{ plan.subtitle }}
                  </p>
                </div>
                <span
                  v-if="plan.popular"
                  class="rounded-full bg-[#009CDC]/15 px-3 py-1 text-[11px] font-medium text-[#009CDC]"
                >
                  Paling populer
                </span>
              </div>

              <div class="mt-6 flex items-baseline gap-1.5">
                <span class="font-display text-3xl font-semibold tracking-tight tabular-nums sm:text-4xl">
                  {{ isAnnual ? plan.annual : plan.monthly }}
                </span>
                <span v-if="plan.period" class="lp-text-muted text-sm font-medium">
                  {{ plan.period }}
                </span>
              </div>
              <p v-if="plan.customNote" class="lp-text-muted mt-1 text-xs font-medium">
                {{ plan.customNote }}
              </p>
              <p v-else-if="isAnnual" class="mt-1 text-xs font-medium text-[#10B981]">
                Ditagih per tahun (hemat 20%)
              </p>
              <p v-else class="lp-text-muted mt-1 text-xs">
                Tanpa kontrak mengikat, batal kapan saja
              </p>

              <ul class="mt-7 space-y-3">
                <li
                  v-for="feat in plan.features"
                  :key="feat"
                  class="flex items-start gap-2.5 text-sm"
                >
                  <Check class="mt-0.5 h-4 w-4 shrink-0 text-[#10B981]" />
                  <span>{{ feat }}</span>
                </li>
              </ul>
            </div>

            <div class="mt-8 pt-4">
              <a
                :href="plan.ctaHref"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex w-full items-center justify-center rounded-md px-5 py-3 text-sm font-medium transition-colors"
                :class="
                  plan.popular
                    ? 'lp-btn-primary text-white'
                    : 'lp-btn-outline border'
                "
              >
                {{ plan.ctaLabel }}
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 9. TESTIMONIALS (3 Kartu dengan 5 bintang) -->
    <section class="lp-section-alt border-y py-20 lg:py-24">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal mx-auto max-w-2xl text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Dirancang dari lapangan
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Cerita dari Pengelola ISP &amp; RT/RW Net
          </h2>
        </div>

        <div class="mt-12 grid grid-cols-1 gap-6 md:grid-cols-3">
          <blockquote
            v-for="item in testimonials"
            :key="item.name"
            class="lp-card lp-reveal flex flex-col justify-between p-7"
          >
            <div>
              <div class="mb-4 flex items-center gap-1 text-amber-400">
                <Star v-for="n in 5" :key="n" class="h-4 w-4 fill-amber-400" />
              </div>
              <p class="lp-text-muted text-sm leading-relaxed">
                “{{ item.quote }}”
              </p>
            </div>
            <footer class="mt-6 border-t border-[var(--lp-border)] pt-4">
              <div class="font-display text-sm font-semibold">{{ item.name }}</div>
              <div class="lp-text-muted mt-0.5 text-xs">{{ item.role }}</div>
            </footer>
          </blockquote>
        </div>
      </div>
    </section>

    <!-- 10. FAQ (Accordion Interaktif — 5 Pertanyaan) -->
    <section id="faq" class="lp-section-main py-20 lg:py-24">
      <div class="mx-auto max-w-3xl px-4 sm:px-6 lg:px-8">
        <div class="lp-reveal text-center">
          <span class="lp-eyebrow text-xs font-medium">
            Pertanyaan umum
          </span>
          <h2 class="font-display mt-3 text-2xl font-semibold tracking-tight sm:text-4xl">
            Yang Sering Ditanyakan Seputar Onebit RADIUS
          </h2>
        </div>

        <div class="mt-10 space-y-3.5">
          <div
            v-for="(faq, idx) in faqs"
            :key="faq.q"
            class="lp-card lp-reveal overflow-hidden"
          >
            <button
              type="button"
              @click="openFaq = openFaq === idx ? -1 : idx"
              class="flex w-full items-center justify-between gap-4 px-6 py-5 text-left"
              :aria-expanded="openFaq === idx"
            >
              <span class="font-display text-sm font-semibold sm:text-base">{{ faq.q }}</span>
              <ChevronDown
                class="h-5 w-5 shrink-0 text-[#009CDC] transition-transform duration-200"
                :class="openFaq === idx ? 'rotate-180' : ''"
              />
            </button>
            <div
              v-show="openFaq === idx"
              class="lp-text-muted border-t border-[var(--lp-border)] px-6 pb-5 pt-4 text-sm leading-relaxed"
            >
              {{ faq.a }}
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 11. FINAL CTA BANNER -->
    <section class="lp-section-alt border-t py-20">
      <div class="mx-auto max-w-5xl px-4 sm:px-6 lg:px-8">
        <div class="lp-cta-banner lp-reveal relative overflow-hidden rounded-xl border p-8 text-center sm:p-12 lg:p-16">
          <div class="relative">
            <span class="lp-pill-hero inline-flex items-center rounded-full border px-4 py-1.5 text-xs font-medium">
              Free Trial 14 Hari — Bantuan Setup MikroTik Gratis
            </span>

            <h2 class="font-display mx-auto mt-5 max-w-2xl text-2xl font-semibold tracking-tight sm:text-4xl">
              Siap Merapikan MikroTik &amp; Tagihan ISP Anda?
            </h2>

            <p class="lp-text-muted mx-auto mt-4 max-w-xl text-sm leading-relaxed sm:text-base">
              Tim engineer Onebit siap membantu migrasi file <code class="lp-inline-code rounded px-1.5 py-0.5 text-xs">.rsc</code> dan aktivasi Auto-Configure router Anda sampai siap jalan.
            </p>

            <div class="mt-8 flex flex-col items-center justify-center gap-3.5 sm:flex-row">
              <a
                href="#harga"
                @click.prevent="scrollToSection('#harga')"
                class="lp-btn-primary inline-flex w-full items-center justify-center gap-2 rounded-md px-7 py-3.5 text-sm font-medium text-white transition-colors sm:w-auto sm:text-base"
              >
                Mulai Gratis Sekarang →
              </a>
              <a
                :href="WA_URL"
                target="_blank"
                rel="noopener noreferrer"
                class="lp-btn-outline inline-flex w-full items-center justify-center gap-2 rounded-md border px-7 py-3.5 text-sm font-medium transition-colors sm:w-auto sm:text-base"
              >
                <MessageCircle class="h-4 w-4 text-[#10B981]" />
                Chat Tim Onebit di WhatsApp
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 12. FOOTER (4 Kolom) -->
    <footer class="lp-section-main border-t py-14">
      <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div class="grid grid-cols-1 gap-10 md:grid-cols-2 lg:grid-cols-4">
          <!-- Kolom 1: Brand -->
          <div>
            <div class="flex items-center gap-2.5">
              <img
                :src="isDark ? '/onebit-logo-white.png' : '/onebit-logo-dark.png'"
                alt="Onebit RADIUS"
                class="h-7 w-auto object-contain"
              />
              <span class="lp-badge-pill rounded-full px-2.5 py-0.5 text-[10px] font-bold tracking-wider uppercase">
                RADIUS
              </span>
            </div>
            <p class="lp-text-muted mt-4 text-sm leading-relaxed">
              Lahir dari Lapangan, Bukan Hanya Teori. Bagian dari ekosistem infrastruktur digital Onebit Digital Service.
            </p>
            <div class="lp-text-muted mt-5 space-y-2 text-sm">
              <a href="mailto:info@onebit.id" class="flex items-center gap-2 transition hover:text-[#009CDC]">
                <Mail class="h-4 w-4 text-[#009CDC]" />
                info@onebit.id
              </a>
              <a :href="WA_URL" target="_blank" rel="noopener noreferrer" class="flex items-center gap-2 transition hover:text-[#009CDC]">
                <Phone class="h-4 w-4 text-[#10B981]" />
                +62 831-9404-7621
              </a>
            </div>
          </div>

          <!-- Kolom 2: Produk -->
          <div>
            <h4 class="font-display text-sm font-semibold">Produk</h4>
            <ul class="lp-text-muted mt-4 space-y-2.5 text-sm">
              <li><a href="#fitur" @click.prevent="scrollToSection('#fitur')" class="transition hover:text-[#009CDC]">Fitur</a></li>
              <li><a href="#cara-kerja" @click.prevent="scrollToSection('#cara-kerja')" class="transition hover:text-[#009CDC]">Cara Kerja</a></li>
              <li><a href="#integrasi" @click.prevent="scrollToSection('#integrasi')" class="transition hover:text-[#009CDC]">Integrasi</a></li>
              <li><a href="#harga" @click.prevent="scrollToSection('#harga')" class="transition hover:text-[#009CDC]">Harga Paket</a></li>
              <li><router-link to="/login" class="transition hover:text-[#009CDC]">Login Admin</router-link></li>
            </ul>
          </div>

          <!-- Kolom 3: Ekosistem Onebit -->
          <div>
            <h4 class="font-display text-sm font-semibold">Ekosistem Onebit</h4>
            <ul class="lp-text-muted mt-4 space-y-2.5 text-sm">
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">onebit.id</a></li>
              <li><a href="https://billing.onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Bill On Me (billing.onebit.id)</a></li>
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Managed Network BGP</a></li>
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Onebit MSP Portal</a></li>
            </ul>
          </div>

          <!-- Kolom 4: Perusahaan -->
          <div>
            <h4 class="font-display text-sm font-semibold">Perusahaan</h4>
            <ul class="lp-text-muted mt-4 space-y-2.5 text-sm">
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Tentang Onebit</a></li>
              <li><a :href="WA_URL" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Hubungi Kami</a></li>
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Kebijakan Privasi</a></li>
              <li><a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">Syarat &amp; Ketentuan</a></li>
            </ul>
          </div>
        </div>

        <!-- Bottom Bar -->
        <div
          class="lp-text-muted mt-12 flex flex-col items-center justify-between gap-4 border-t border-[var(--lp-border)] pt-8 text-xs sm:flex-row"
        >
          <p>© 2026 Onebit Digital Service. All rights reserved.</p>
          <div class="flex items-center gap-5">
            <a href="https://instagram.com/onebit_id" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#009CDC]">
              Instagram @onebit_id
            </a>
            <a :href="WA_URL" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#10B981]">
              WhatsApp
            </a>
            <a href="https://onebit.id" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1 transition hover:text-[#009CDC]">
              <Globe class="h-3.5 w-3.5" />
              Website
            </a>
          </div>
        </div>
      </div>
    </footer>
  </div>
</template>

<style scoped>
.font-display {
  font-family: 'Plus Jakarta Sans', 'Inter', sans-serif;
}

/* Theme Variables */
.lp-dark {
  --lp-bg: #090D14;
  --lp-bg-alt: #0C111B;
  --lp-surface: #0F1520;
  --lp-surface-solid: #0F1520;
  --lp-border: rgba(148, 163, 184, 0.12);
  --lp-text: #F8FAFC;
  --lp-text-muted: #94A3B8;
  --lp-nav-bg: rgba(9, 13, 20, 0.88);
  background-color: var(--lp-bg);
  color: var(--lp-text);
}

.lp-light {
  --lp-bg: #F8FAFC;
  --lp-bg-alt: #F1F5F9;
  --lp-surface: #FFFFFF;
  --lp-surface-solid: #FFFFFF;
  --lp-border: #E2E8F0;
  --lp-text: #0F172A;
  --lp-text-muted: #475569;
  --lp-nav-bg: rgba(248, 250, 252, 0.90);
  background-color: var(--lp-bg);
  color: var(--lp-text);
}

.lp-section-main {
  background-color: var(--lp-bg);
  border-color: var(--lp-border);
}

.lp-section-alt {
  background-color: var(--lp-bg-alt);
  border-color: var(--lp-border);
}

.lp-navbar {
  background-color: var(--lp-nav-bg);
  border-color: var(--lp-border);
}

.lp-mobile-drawer {
  background-color: var(--lp-bg);
  border-color: var(--lp-border);
}

.lp-text-muted {
  color: var(--lp-text-muted);
}

.lp-nav-link {
  color: var(--lp-text-muted);
}
.lp-nav-link:hover {
  color: #009CDC;
}

.lp-eyebrow {
  color: #0077B6;
}
.lp-dark .lp-eyebrow {
  color: #009CDC;
}

.lp-accent-text {
  color: #0077B6;
}
.lp-dark .lp-accent-text {
  color: #009CDC;
}

.lp-badge-pill {
  background: rgba(0, 156, 220, 0.14);
  color: #009CDC;
  border: 1px solid rgba(0, 156, 220, 0.28);
}
.lp-light .lp-badge-pill {
  background: rgba(0, 156, 220, 0.10);
  color: #0060B6;
  border-color: rgba(0, 96, 182, 0.22);
}

.lp-pill-hero {
  background: var(--lp-surface);
  border-color: var(--lp-border);
}

.lp-inline-code {
  background: rgba(0, 156, 220, 0.14);
  color: #009CDC;
}
.lp-light .lp-inline-code {
  background: rgba(0, 156, 220, 0.10);
  color: #0060B6;
}

.lp-btn-primary {
  background-color: #009CDC;
}
.lp-btn-primary:hover {
  background-color: #0088BE;
}

.lp-btn-outline {
  border-color: var(--lp-border);
  background: var(--lp-surface);
  color: var(--lp-text);
}
.lp-btn-outline:hover {
  border-color: #009CDC;
}

.lp-icon-btn {
  border-color: var(--lp-border);
  background: var(--lp-surface);
  color: var(--lp-text);
}
.lp-icon-btn:hover {
  border-color: #009CDC;
}

/* Cards */
.lp-card {
  border-radius: 12px;
  border: 1px solid var(--lp-border);
  background: var(--lp-surface);
  transition: border-color 0.2s ease;
}
.lp-card:hover {
  border-color: rgba(0, 156, 220, 0.35);
}

.lp-card-popular {
  border-color: #009CDC;
  border-top-width: 2px;
}

.lp-icon-box {
  background: rgba(0, 156, 220, 0.10);
  border: 1px solid rgba(0, 156, 220, 0.20);
}

.lp-icon-box-warn {
  background: rgba(251, 191, 36, 0.10);
  border: 1px solid rgba(251, 191, 36, 0.20);
}

.lp-feature-tag {
  background: rgba(0, 156, 220, 0.10);
  color: #009CDC;
}
.lp-light .lp-feature-tag {
  background: rgba(0, 156, 220, 0.10);
  color: #0060B6;
}

.lp-step-badge {
  background: rgba(0, 156, 220, 0.12);
  border: 1px solid rgba(0, 156, 220, 0.28);
  color: #009CDC;
}
.lp-light .lp-step-badge {
  color: #0060B6;
}

.lp-cta-banner {
  background: var(--lp-surface);
  border-color: var(--lp-border);
  border-top: 2px solid #009CDC;
}

/* Marquee */
.lp-marquee-pill {
  background: var(--lp-surface);
  border-color: var(--lp-border);
  color: var(--lp-text);
}

.lp-marquee-wrapper {
  mask-image: linear-gradient(to right, transparent, black 8%, black 92%, transparent);
  -webkit-mask-image: linear-gradient(to right, transparent, black 8%, black 92%, transparent);
}

.lp-marquee-track {
  animation: lp-marquee 28s linear infinite;
}
.lp-marquee-wrapper:hover .lp-marquee-track {
  animation-play-state: paused;
}

@keyframes lp-marquee {
  0% {
    transform: translateX(0);
  }
  100% {
    transform: translateX(-50%);
  }
}

/* Scroll Reveal */
.lp-reveal {
  opacity: 0;
  transform: translateY(18px);
  transition: opacity 0.55s ease, transform 0.55s ease;
}
.lp-reveal.lp-visible {
  opacity: 1;
  transform: translateY(0);
}
</style>
