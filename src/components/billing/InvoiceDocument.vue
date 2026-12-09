<script setup>
import { computed } from 'vue'

const props = defineProps({
  invoice: { type: Object, required: true },
})

const brandTitle = computed(() => {
  return props.invoice.tenantBrandName || props.invoice.tenantName || 'Layanan Internet'
})

const companyAddress = computed(() => {
  const parts = [props.invoice.tenantAddress, props.invoice.tenantCity].filter(Boolean)
  return parts.join(', ')
})

const companyContacts = computed(() => {
  const parts = []
  if (props.invoice.tenantPhone) parts.push(`Telp: ${props.invoice.tenantPhone}`)
  if (props.invoice.tenantEmail) parts.push(props.invoice.tenantEmail)
  if (props.invoice.tenantWebsite) parts.push(props.invoice.tenantWebsite)
  return parts.join(' • ')
})

const statusMeta = computed(() => {
  switch (props.invoice.status) {
    case 'PAID':
      return { label: 'LUNAS', cls: 'bg-emerald-50 text-emerald-700 border-emerald-300' }
    case 'OVERDUE':
      return { label: 'JATUH TEMPO', cls: 'bg-rose-50 text-rose-700 border-rose-300' }
    case 'CANCELLED':
      return { label: 'DIBATALKAN', cls: 'bg-slate-100 text-slate-600 border-slate-300' }
    default:
      return { label: 'BELUM BAYAR', cls: 'bg-amber-50 text-amber-700 border-amber-300' }
  }
})

function formatRupiah(val) {
  if (val === undefined || val === null) return 'Rp 0'
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
  }).format(val)
}
</script>

<template>
  <div
    id="printable-invoice-document"
    class="w-full max-w-[210mm] mx-auto bg-white text-slate-900 p-8 sm:p-10 rounded-xl border border-slate-200 shadow-sm font-sans print:border-none print:shadow-none print:rounded-none print:p-0 print:max-w-none"
  >
    <!-- Document Header: Tenant Brand & Logo -->
    <div class="flex flex-col sm:flex-row print:flex-row sm:items-start print:items-start justify-between gap-6 pb-6 border-b-2 border-slate-900">
      <div class="flex items-start gap-4">
        <img
          v-if="invoice.tenantLogo"
          :src="invoice.tenantLogo"
          :alt="brandTitle"
          class="h-14 w-auto max-w-[140px] object-contain shrink-0"
        />
        <div>
          <h2 class="text-xl font-extrabold tracking-tight text-slate-950">{{ brandTitle }}</h2>
          <p v-if="invoice.tenantName && invoice.tenantBrandName && invoice.tenantName !== invoice.tenantBrandName" class="text-xs font-medium text-slate-600">
            {{ invoice.tenantName }}
          </p>
          <p v-if="companyAddress" class="text-xs text-slate-500 mt-1 max-w-sm leading-relaxed">
            {{ companyAddress }}
          </p>
          <p v-if="companyContacts" class="text-xs text-slate-500 mt-0.5">
            {{ companyContacts }}
          </p>
          <p v-if="invoice.tenantTaxId" class="text-xs text-slate-500 mt-0.5 font-mono">
            NPWP: {{ invoice.tenantTaxId }}
          </p>
        </div>
      </div>

      <div class="sm:text-right print:text-right shrink-0">
        <p class="text-2xl font-black tracking-widest text-slate-900 uppercase">INVOICE</p>
        <p class="text-xs font-mono font-semibold text-slate-600 mt-1">{{ invoice.invoiceNumber }}</p>
        <div class="mt-2">
          <span
            class="inline-block px-3 py-1 text-[11px] font-bold tracking-wider uppercase rounded border"
            :class="statusMeta.cls"
          >
            {{ statusMeta.label }}
          </span>
        </div>
      </div>
    </div>

    <!-- Billing & Invoice Metadata -->
    <div class="grid grid-cols-1 sm:grid-cols-2 print:grid-cols-2 gap-6 py-6 border-b border-slate-200 text-xs">
      <div>
        <p class="text-[11px] font-bold uppercase tracking-wider text-slate-400 mb-1.5">Ditagihkan Kepada</p>
        <p class="text-sm font-bold text-slate-950">{{ invoice.customerName }}</p>
        <p class="text-slate-600 mt-0.5">ID Pelanggan (CID): <span class="font-mono font-semibold text-slate-800">{{ invoice.username }}</span></p>
        <p v-if="invoice.phoneNumber" class="text-slate-600 mt-0.5">No. Telepon: {{ invoice.phoneNumber }}</p>
      </div>

      <div class="sm:text-right print:text-right space-y-1.5">
        <p class="text-[11px] font-bold uppercase tracking-wider text-slate-400 mb-1.5">Informasi Tagihan</p>
        <p><span class="text-slate-500">Tanggal Terbit:</span> <span class="font-semibold text-slate-900">{{ invoice.createdAt }}</span></p>
        <p><span class="text-slate-500">Jatuh Tempo:</span> <span class="font-semibold text-slate-900">{{ invoice.dueDate }}</span></p>
        <p v-if="invoice.paidAt">
          <span class="text-slate-500">Tanggal Lunas:</span>
          <span class="font-semibold text-emerald-700">{{ invoice.paidAt }}</span>
        </p>
      </div>
    </div>

    <!-- Line Items Table -->
    <div class="py-6">
      <table class="w-full text-xs border-collapse">
        <thead>
          <tr class="border-b-2 border-slate-200 text-slate-500 uppercase tracking-wider text-[11px]">
            <th class="py-2.5 text-left font-bold">Deskripsi Layanan</th>
            <th class="py-2.5 text-center font-bold">Periode Layanan</th>
            <th class="py-2.5 text-right font-bold">Jumlah</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr>
            <td class="py-4 pr-4">
              <p class="font-bold text-slate-900 text-sm">Layanan Internet Broadband</p>
              <p class="text-slate-500 mt-0.5">Paket: {{ invoice.profileName || 'Regular' }}</p>
            </td>
            <td class="py-4 px-2 text-center text-slate-700 whitespace-nowrap">
              {{ invoice.periodStart }} s/d {{ invoice.periodEnd }}
            </td>
            <td class="py-4 pl-4 text-right font-semibold text-slate-900 whitespace-nowrap text-sm">
              {{ formatRupiah(invoice.subtotal || invoice.amount) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Summary Totals -->
    <div class="flex justify-end pt-2 pb-6 border-t border-slate-200">
      <div class="w-full sm:w-72 print:w-72 space-y-2 text-xs">
        <div v-if="invoice.ppnAmount > 0" class="flex justify-between text-slate-600">
          <span>Subtotal</span>
          <span class="font-semibold text-slate-900">{{ formatRupiah(invoice.subtotal) }}</span>
        </div>
        <div v-if="invoice.ppnAmount > 0" class="flex justify-between text-slate-600">
          <span>PPN ({{ invoice.ppnRate }}%)</span>
          <span class="font-semibold text-slate-900">{{ formatRupiah(invoice.ppnAmount) }}</span>
        </div>
        <div class="flex justify-between items-center pt-2.5 border-t-2 border-slate-900 text-sm font-extrabold text-slate-950">
          <span>Total Tagihan</span>
          <span class="text-base">{{ formatRupiah(invoice.amount) }}</span>
        </div>
      </div>
    </div>

    <!-- Payment Info / Notes -->
    <div v-if="invoice.paymentMethod || invoice.notes" class="space-y-2 mb-6">
      <div v-if="invoice.paymentMethod" class="text-xs bg-slate-50 p-3 rounded-lg border border-slate-200 flex flex-wrap justify-between gap-2">
        <span>Metode Pembayaran: <strong class="uppercase">{{ invoice.paymentMethod }}</strong></span>
        <span v-if="invoice.paymentReference">No. Referensi: <strong class="font-mono">{{ invoice.paymentReference }}</strong></span>
      </div>
      <div v-if="invoice.notes" class="text-xs text-slate-600 bg-slate-50 p-3 rounded-lg border border-slate-200">
        <span class="font-semibold text-slate-700">Catatan:</span> {{ invoice.notes }}
      </div>
    </div>

    <!-- Footer -->
    <div class="pt-5 border-t border-slate-200 text-center text-[11px] text-slate-400 space-y-1">
      <p>Terima kasih telah menggunakan layanan <strong class="text-slate-600">{{ brandTitle }}</strong>.</p>
      <p>Dokumen ini diterbitkan secara elektronik dan merupakan bukti tagihan/pembayaran yang sah.</p>
    </div>
  </div>
</template>
