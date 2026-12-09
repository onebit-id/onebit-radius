import { apiGet, apiPost } from './client.js'

export function list(params = {}) {
  const query = new URLSearchParams()
  if (params.status) query.append('status', params.status) // ACTIVE, CLOSED, ALL
  if (params.username) query.append('username', params.username)
  if (params.search) query.append('search', params.search)
  if (params.limit) query.append('limit', params.limit)
  const qs = query.toString()
  return apiGet(`/radacct${qs ? `?${qs}` : ''}`)
}

export function getStats() {
  return apiGet('/radacct/stats')
}

export function kick(username) {
  return apiPost(`/radacct/kick?username=${encodeURIComponent(username)}`, {})
}
