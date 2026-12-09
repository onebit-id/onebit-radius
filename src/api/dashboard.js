import { apiGet } from './client.js'

export function getDashboardStats() {
  return apiGet('/dashboard/stats')
}
