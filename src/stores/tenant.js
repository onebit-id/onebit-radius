import { defineStore } from 'pinia'
import { apiGet } from '../api/client.js'

const SELECTED_TENANT_KEY = 'selected_tenant_id'

export const useTenantStore = defineStore('tenant', {
  state: () => ({
    tenants: [],
    selectedTenantId: localStorage.getItem(SELECTED_TENANT_KEY) || '',
    loading: false,
    error: null,
  }),
  getters: {
    selectedTenant: (state) => {
      if (!state.selectedTenantId || state.selectedTenantId === 'all') return null
      return state.tenants.find((t) => String(t.id) === String(state.selectedTenantId)) ?? null
    },
    selectedTenantName: (state) => {
      if (!state.selectedTenantId || state.selectedTenantId === 'all') return 'Semua Tenant (All)'
      const found = state.tenants.find((t) => String(t.id) === String(state.selectedTenantId))
      return found ? found.name : 'Semua Tenant (All)'
    },
  },
  actions: {
    async fetchTenants() {
      this.loading = true
      this.error = null
      try {
        const res = await apiGet('/tenants')
        this.tenants = res || []
      } catch (e) {
        this.error = e.message
      } finally {
        this.loading = false
      }
    },
    setTenantId(id) {
      const val = (id === 'all' || !id) ? '' : String(id)
      this.selectedTenantId = val
      if (val) {
        localStorage.setItem(SELECTED_TENANT_KEY, val)
      } else {
        localStorage.removeItem(SELECTED_TENANT_KEY)
      }
      window.dispatchEvent(new CustomEvent('tenant-changed', { detail: { tenantId: val } }))
    },
  },
})
