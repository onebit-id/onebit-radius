import { apiGet, apiPost, apiDelete } from './client.js'

export function list(params = {}) {
  const query = new URLSearchParams()
  if (params.status) query.append('status', params.status)
  if (params.profileId) query.append('profileId', params.profileId)
  if (params.batchId) query.append('batchId', params.batchId)
  if (params.search) query.append('search', params.search)
  if (params.limit) query.append('limit', params.limit)
  const qs = query.toString()
  return apiGet(`/hotspot-vouchers${qs ? `?${qs}` : ''}`)
}

export function listBatches() {
  return apiGet('/hotspot-vouchers/batches')
}

export function getStats() {
  return apiGet('/hotspot-vouchers/stats')
}

export function generate(payload) {
  return apiPost('/hotspot-vouchers/generate', payload)
}

export function remove(id) {
  return apiDelete(`/hotspot-vouchers/${id}`)
}

export function removeBatch(batchId) {
  return apiDelete(`/hotspot-vouchers/batch/${encodeURIComponent(batchId)}`)
}

export function kick(code) {
  return apiPost(`/hotspot-vouchers/kick?code=${encodeURIComponent(code)}`, {})
}
