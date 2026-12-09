import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export function list() {
  return apiGet('/nas')
}

export function create(payload) {
  return apiPost('/nas', payload)
}

export function update(id, payload) {
  return apiPut(`/nas/${id}`, payload)
}

export function remove(id) {
  return apiDelete(`/nas/${id}`)
}

export function configurePPPoE(id, payload) {
  return apiPost(`/nas/${id}/configure-pppoe`, payload)
}
