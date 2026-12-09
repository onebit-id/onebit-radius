import { defineStore } from 'pinia'
import { apiPost, apiGet } from '../api/client.js'

const TOKEN_KEY = 'radius_token'
const USER_KEY = 'radius_user'

function loadUser() {
  const raw = localStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw)
  } catch {
    return null
  }
}

export const useAuthStore = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem(TOKEN_KEY) || null,
    user: loadUser(),
  }),
  getters: {
    isAuthenticated: (state) => !!state.token,
    role: (state) => state.user?.role ?? null,
    tenantId: (state) => state.user?.tenantId ?? null,
  },
  actions: {
    async login(username, password, turnstileToken = '') {
      const payload = { username, password }
      if (turnstileToken) {
        payload.turnstileToken = turnstileToken
      }
      const res = await apiPost('/auth/login', payload)
      this.token = res.token
      this.user = res.user
      localStorage.setItem(TOKEN_KEY, res.token)
      localStorage.setItem(USER_KEY, JSON.stringify(res.user))
    },
    async loginCustomer(username, password, turnstileToken = '') {
      const res = await apiPost('/customer/auth/login', { username, password, turnstileToken })
      this.token = res.token
      this.user = res.user
      localStorage.setItem(TOKEN_KEY, res.token)
      localStorage.setItem(USER_KEY, JSON.stringify(res.user))
    },
    logout() {
      this.token = null
      this.user = null
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(USER_KEY)
    },
    async fetchMe() {
      if (!this.token) return
      try {
        const endpoint = this.role === 'customer' ? '/customer/me' : '/auth/me'
        const user = await apiGet(endpoint)
        this.user = user
        localStorage.setItem(USER_KEY, JSON.stringify(user))
      } catch {
        this.logout()
      }
    },
  },
})
