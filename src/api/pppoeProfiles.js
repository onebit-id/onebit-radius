import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/pppoe-profiles')
}

export function create(payload) {
  return apiPost('/pppoe-profiles', payload)
}

export function update(id, payload) {
  return apiPut(`/pppoe-profiles/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/pppoe-profiles/${id}`)
}
