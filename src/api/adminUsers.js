import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/admin-users')
}

export function create(payload) {
  return apiPost('/admin-users', payload)
}

export function update(id, payload) {
  return apiPut(`/admin-users/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/admin-users/${id}`)
}
