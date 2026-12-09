import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/pppoe-users')
}

export function create(payload) {
  return apiPost('/pppoe-users', payload)
}

export function update(id, payload) {
  return apiPut(`/pppoe-users/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/pppoe-users/${id}`)
}

export function kick(id) {
  return apiPost(`/pppoe-users/${id}/kick`, {})
}


export function importRsc(payload) {
  return apiPost('/pppoe-users/import', payload)
}
