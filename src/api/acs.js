import { apiGet, apiPost, apiDelete } from './client.js'

export const acsApi = {
  status: () => apiGet('/acs/status'),
  setupDefaults: () => apiPost('/acs/setup-defaults', {}),
  listDevices: (search = '') => apiGet(`/acs/devices${search ? `?search=${encodeURIComponent(search)}` : ''}`),
  claimDevice: (data) => apiPost('/acs/devices/claim', data),
  getDevice: (id) => apiGet(`/acs/devices/${encodeURIComponent(id)}`),
  pushAction: (id, data) => apiPost(`/acs/devices/${encodeURIComponent(id)}/action`, data),
  addTag: (id, tag) => apiPost(`/acs/devices/${encodeURIComponent(id)}/tags`, { tag }),
  removeTag: (id, tag) => apiDelete(`/acs/devices/${encodeURIComponent(id)}/tags/${encodeURIComponent(tag)}`),
  deleteDevice: (id) => apiDelete(`/acs/devices/${encodeURIComponent(id)}`),
  listFaults: () => apiGet('/acs/faults'),
  deleteFault: (id) => apiDelete(`/acs/faults/${encodeURIComponent(id)}`),
  listConfig: () => apiGet('/acs/config'),
}
