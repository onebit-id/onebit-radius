import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/tenants')
}

export function create(payload) {
  return apiPost('/tenants', payload)
}

export function update(id, payload) {
  return apiPut(`/tenants/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/tenants/${id}`)
}

export function get(id) {
  return apiGet(`/tenants/${id}`)
}
