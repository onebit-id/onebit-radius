import { apiGet, apiPut, apiDownload } from './client.js'

// Effective (read-only) recap settings for the tenant in scope.
export function getRekapSettings() {
  return apiGet('/reports/rekap-bulanan/settings')
}

// Recap of the tenant in scope. payload holds only the monthly values.
export function exportRekapBulanan(payload) {
  return apiDownload('/reports/rekap-bulanan/export', payload, `rekap-bulanan-${payload.month}.xlsx`)
}

// Superadmin: one workbook with a summary sheet + one sheet per reseller.
export function exportRekapAll(payload) {
  return apiDownload('/reports/rekap-bulanan/export-all', payload, `rekap-semua-reseller-${payload.month}.xlsx`)
}

// ISP identity (one per installation).
export function getIspSettings() {
  return apiGet('/isp-settings')
}

export function updateIspSettings(settings) {
  return apiPut('/isp-settings', settings)
}

// Per-reseller recap contract (share is only writable by superadmin).
export function getTenantRekap(tenantId) {
  return apiGet(`/tenants/${tenantId}/rekap`)
}

export function updateTenantRekap(tenantId, data) {
  return apiPut(`/tenants/${tenantId}/rekap`, data)
}
