import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import 'leaflet.markercluster'
import 'leaflet.markercluster/dist/MarkerCluster.Default.css'

export const DEFAULT_CENTER = [-6.2088, 106.8456] // Jakarta fallback
export const DEFAULT_ZOOM = 13

export function createStreetLayer() {
  return L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
    maxZoom: 19,
    attribution: '&copy; OpenStreetMap contributors',
  })
}

export function createSatelliteLayer() {
  return L.tileLayer(
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
    {
      maxZoom: 19,
      attribution: '&copy; Esri &mdash; Source: Esri, Maxar, Earthstar Geographics',
    }
  )
}

export function makePinIcon({ color, ring = '#ffffff', symbol = '', size = 28, shape = 'circle' }) {
  const radius = shape === 'square' ? '8px' : '9999px'
  const html = `
    <div style="
      width:${size}px;height:${size}px;border-radius:${radius};
      background:${color};border:2.5px solid ${ring};
      box-shadow:0 3px 10px rgba(15,23,42,0.35);
      display:flex;align-items:center;justify-content:center;
      color:#fff;font-weight:700;font-size:${Math.round(size * 0.38)}px;
      font-family:system-ui,-apple-system,sans-serif;line-height:1;
    ">${symbol}</div>
  `
  return L.divIcon({
    html,
    className: 'onebit-map-pin',
    iconSize: [size, size],
    iconAnchor: [size / 2, size / 2],
    popupAnchor: [0, -size / 2],
  })
}

export function getPopIcon() {
  return makePinIcon({ color: '#2563eb', symbol: 'POP', size: 34, shape: 'square' })
}

export function getOdpIcon(odp) {
  let color = '#10b981' // emerald
  if (odp.status === 'Maintenance') {
    color = '#f59e0b' // amber
  } else if (odp.status === 'Full' || (odp.capacity > 0 && odp.usedPorts >= odp.capacity)) {
    color = '#ef4444' // red
  } else if (odp.capacity > 0 && odp.usedPorts / odp.capacity >= 0.75) {
    color = '#f59e0b'
  }
  return makePinIcon({ color, symbol: 'ODP', size: 28, shape: 'square' })
}

export function getCustomerIcon(cust) {
  let color = '#10b981' // Active
  if (!cust.enabled || cust.customerStatus === 'Suspended') {
    color = '#64748b' // slate
  } else if (cust.customerStatus === 'Isolated') {
    color = '#ef4444' // red
  }
  return makePinIcon({ color, symbol: '●', size: 20, shape: 'circle' })
}

export function googleMapsUrl(lat, lng) {
  return `https://www.google.com/maps/dir/?api=1&destination=${lat},${lng}`
}
