import { apiGet, apiPut, apiPost } from './client.js'

export function listConfigs() {
  return apiGet('/payment-gateways')
}

export function updateConfig(provider, payload) {
  return apiPut(`/payment-gateways/${provider}`, payload)
}

export function getPublicPaymentChannels(invoiceId) {
  return apiGet(`/public/invoices/${invoiceId}/payment-channels`)
}

export function createPublicPayment(invoiceId, channelCode = '', redirectUrl = '') {
  return apiPost(`/public/invoices/${invoiceId}/pay-pg`, { channelCode, redirectUrl })
}

export function checkInvoiceStatus(invoiceId) {
  return apiGet(`/public/invoices/${invoiceId}/status`)
}
