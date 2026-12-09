import { apiGet, apiPost } from './client.js'

export function customerLogin(username, password) {
  return apiPost('/customer/auth/login', { username, password })
}

export function getCustomerMe() {
  return apiGet('/customer/me')
}

export function getCustomerDashboard() {
  return apiGet('/customer/dashboard')
}

export function getCustomerInvoices(params = {}) {
  const query = new URLSearchParams()
  if (params.status && params.status !== 'ALL') query.append('status', params.status)
  const qs = query.toString()
  return apiGet(`/customer/invoices${qs ? '?' + qs : ''}`)
}

export function getCustomerInvoice(id) {
  return apiGet(`/customer/invoices/${id}`)
}
