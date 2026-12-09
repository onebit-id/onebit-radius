import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/ip-pools')
}

export function create(payload) {
  return apiPost('/ip-pools', payload)
}

export function update(id, payload) {
  return apiPut(`/ip-pools/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/ip-pools/${id}`)
}
