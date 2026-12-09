import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/hotspot-profiles')
}

export function create(payload) {
  return apiPost('/hotspot-profiles', payload)
}

export function update(id, payload) {
  return apiPut(`/hotspot-profiles/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/hotspot-profiles/${id}`)
}
