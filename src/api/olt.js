import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export const oltApi = {
  // OLTs
  listOLTs: () => apiGet('/olts/'),
  createOLT: (data) => apiPost('/olts/', data),
  updateOLT: (id, data) => apiPut(`/olts/${id}`, data),
  deleteOLT: (id) => apiDelete(`/olts/${id}`),
  pollOLT: (id) => apiPost(`/olts/${id}/poll`, {}),
  listProfiles: (id) => apiGet(`/olts/${id}/profiles`),
  syncProfiles: (id) => apiPost(`/olts/${id}/profiles/sync`, {}),
  terminalLogs: (id) => apiGet(`/olts/${id}/terminal/logs`),

  // ONUs
  listONUs: (params = {}) => {
    const qs = new URLSearchParams()
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') qs.set(k, v)
    })
    const q = qs.toString()
    return apiGet(`/onus${q ? `?${q}` : ''}`)
  },
  transceiverHistory: (oltId, ponPort, onuId) =>
    apiGet(`/olts/${oltId}/transceiver-history?pon_port=${encodeURIComponent(ponPort)}&onu_id=${onuId}`),

  // Illegal ONUs & Activation
  listIllegalONUs: () => apiGet('/illegal-onus'),
  listActivations: () => apiGet('/activations'),
  activateONU: (oltId, data) => apiPost(`/olts/${oltId}/activate`, data),

  // Cleanup
  cleanupCandidates: (days = 20) => apiGet(`/cleanup/candidates?days=${days}`),
  runCleanup: (items) => apiPost('/cleanup/run', { items }),
  latestCleanupJob: () => apiGet('/cleanup/job'),
  cleanupLogs: () => apiGet('/cleanup/logs'),

  // SNMP
  listSNMP: () => apiGet('/snmp'),
  listSNMPInterfaces: (oltId) => apiGet(`/olts/${oltId}/snmp/interfaces`),

  // Templates & Hierarchy
  listTemplates: () => apiGet('/olt-templates/'),
  getHierarchy: () => apiGet('/hierarchy/'),
  createHierarchyNode: (level, data) => apiPost(`/hierarchy/${level}`, data),
  updateHierarchyNodeCoords: (level, id, coords) => apiPut(`/hierarchy/${level}/${id}/coords`, coords),
  deleteHierarchyNode: (level, id) => apiDelete(`/hierarchy/${level}/${id}`),
}
