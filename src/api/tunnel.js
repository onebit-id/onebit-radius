import { apiGet, apiPost, apiPut, apiDelete } from './client.js'

export const tunnelApi = {
  // CHR Servers
  listServers: () => apiGet('/tunnel/servers'),
  createServer: (data) => apiPost('/tunnel/servers', data),
  updateServer: (id, data) => apiPut(`/tunnel/servers/${id}`, data),
  deleteServer: (id) => apiDelete(`/tunnel/servers/${id}`),
  serverStatus: (id) => apiGet(`/tunnel/servers/${id}/status`),

  // VPN Accounts
  listAccounts: (serverId) => apiGet(`/tunnel/accounts${serverId ? `?server_id=${serverId}` : ''}`),
  liveAccounts: () => apiGet('/tunnel/accounts/live'),
  createAccount: (data) => apiPost('/tunnel/accounts', data),
  connectAccount: (id) => apiGet(`/tunnel/accounts/${id}/connect`),
  toggleAccount: (id, disabled) => apiPost(`/tunnel/accounts/${id}/toggle`, { disabled }),
  disconnectAccount: (id) => apiPost(`/tunnel/accounts/${id}/disconnect`, {}),
  resetPassword: (id, password = '') => apiPost(`/tunnel/accounts/${id}/reset-password`, { password }),
  registerAsNas: (id, data = {}) => apiPost(`/tunnel/accounts/${id}/register-nas`, data),
  deleteAccount: (id, force = false) => apiDelete(`/tunnel/accounts/${id}${force ? '?force=true' : ''}`),

  // Port Forwards
  listForwards: (accountId) => apiGet(`/tunnel/forwards${accountId ? `?vpn_account_id=${accountId}` : ''}`),
  createForward: (data) => apiPost('/tunnel/forwards', data),
  toggleForward: (id, disabled) => apiPost(`/tunnel/forwards/${id}/toggle`, { disabled }),
  deleteForward: (id, force = false) => apiDelete(`/tunnel/forwards/${id}${force ? '?force=true' : ''}`),
}
