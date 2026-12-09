import { apiGet, apiPost, apiPut, apiPatch, apiDelete } from './client.js'

export const networkMapApi = {
  getMapData: () => apiGet('/network-map'),
  listODPs: () => apiGet('/odps/'),
  createODP: (data) => apiPost('/odps/', data),
  updateODP: (id, data) => apiPut(`/odps/${id}`, data),
  updateODPCoords: (id, coords) => apiPatch(`/odps/${id}/coords`, coords),
  deleteODP: (id) => apiDelete(`/odps/${id}`),
  updateCustomerCoords: (id, data) => apiPatch(`/pppoe-users/${id}/coords`, data),
}
