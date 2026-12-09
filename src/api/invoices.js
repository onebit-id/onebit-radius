import { apiGet, apiPost, apiPut } from './client.js'

export function list(params = {}) {
  const query = new URLSearchParams()
  if (params.status) query.append('status', params.status)
  if (params.userId) query.append('userId', params.userId)
  if (params.search) query.append('search', params.search)
  const qs = query.toString()
  return apiGet(`/invoices${qs ? `?${qs}` : ''}`)
}

export function getInvoice(id) {
  return apiGet(`/invoices/${id}`)
}

export function create(invoice) {
  return apiPost('/invoices', invoice)
}

export function pay(id, data) {
  return apiPost(`/invoices/${id}/pay`, data)
}

export function cancel(id) {
  return apiPost(`/invoices/${id}/cancel`, {})
}

export function generateBatch() {
  return apiPost('/invoices/generate-batch', {})
}

export function checkOverdue() {
  return apiPost('/invoices/check-overdue', {})
}

export function getSettings() {
  return apiGet('/billing/settings')
}

export function updateSettings(settings) {
  return apiPut('/billing/settings', settings)
}

export function syncIsolirRules() {
  return apiPost('/billing/settings/sync-isolir-rules', {})
}

export function getPublicIsolatedInfo(params = {}) {
  const query = new URLSearchParams()
  if (params.cid) query.append('cid', params.cid)
  if (params.ip) query.append('ip', params.ip)
  return apiGet(`/public/isolated-info?${query.toString()}`)
}

export function sendWhatsapp(id) {
  return apiPost(`/invoices/${id}/send-wa`, {})
}
