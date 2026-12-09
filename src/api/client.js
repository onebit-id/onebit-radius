const BASE = '/api'

function authHeaders() {
  const token = localStorage.getItem('radius_token')
  const tenantId = localStorage.getItem('selected_tenant_id')
  const headers = {}
  if (token) headers['Authorization'] = `Bearer ${token}`
  if (tenantId && tenantId !== 'all') headers['X-Tenant-Id'] = tenantId
  return headers
}

async function handle(res) {
  if (res.status === 401) {
    // Lazy import avoids a hard module-load-order dependency between the
    // auth store and this client (the store itself calls apiPost/apiGet).
    const { useAuthStore } = await import('../stores/auth.js')
    const auth = useAuthStore()
    const isCustomer = auth.role === 'customer' || location.pathname.startsWith('/customer')
    auth.logout()
    if (isCustomer) {
      if (location.pathname !== '/customer/login') location.href = '/customer/login'
    } else {
      if (location.pathname !== '/login') location.href = '/login'
    }
  }
  if (!res.ok) {
    let message = res.statusText
    try {
      const body = await res.json()
      if (body?.error) message = body.error
    } catch {
      // ignore non-JSON error bodies
    }
    throw new Error(message)
  }
  if (res.status === 204) return null
  return res.json()
}

export function apiGet(path) {
  return fetch(`${BASE}${path}`, { headers: { ...authHeaders() } }).then(handle)
}

export function apiPost(path, body) {
  return fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify(body),
  }).then(handle)
}

export function apiPut(path, body) {
  return fetch(`${BASE}${path}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify(body),
  }).then(handle)
}

export function apiPatch(path, body) {
  return fetch(`${BASE}${path}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify(body),
  }).then(handle)
}

export function apiDelete(path) {
  return fetch(`${BASE}${path}`, { method: 'DELETE', headers: { ...authHeaders() } }).then(handle)
}

// apiDownload POSTs a JSON body and saves the binary response as a file,
// using the server's Content-Disposition filename when present.
export async function apiDownload(path, body, fallbackName = 'download') {
  const res = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders() },
    body: JSON.stringify(body),
  })
  if (!res.ok) return handle(res)
  const disposition = res.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?([^"]+)"?/)
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = match ? match[1] : fallbackName
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
