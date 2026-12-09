import { apiGet, apiPost, apiPut } from './client.js'

const base = (tenantId) => `/tenants/${tenantId}/whatsapp`

export const getState = (tenantId) => apiGet(base(tenantId))
export const refresh = (tenantId) => apiPost(`${base(tenantId)}/refresh`, {})
export const login = (tenantId) => apiPost(`${base(tenantId)}/login`, {})
export const logout = (tenantId) => apiPost(`${base(tenantId)}/logout`, {})
export const updateSettings = (tenantId, payload) => apiPut(`${base(tenantId)}/settings`, payload)
export const getOutbox = (tenantId) => apiGet(`${base(tenantId)}/outbox`)
