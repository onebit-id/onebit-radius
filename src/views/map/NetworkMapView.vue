<script setup>
import { ref, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import L from 'leaflet'
import {
  MapPin,
  Plus,
  Layers,
  LocateFixed,
  Maximize2,
  Search,
  Edit3,
  Trash2,
  X,
  PanelRightClose,
  PanelRightOpen,
  Radio,
  Box,
  Users,
  GitBranch,
  AlertCircle,
} from '@lucide/vue'
import { networkMapApi } from '../../api/networkMap.js'
import { oltApi } from '../../api/olt.js'
import { useAuthStore } from '../../stores/auth.js'
import { useToastStore } from '../../stores/toast.js'
import { useConfirmStore } from '../../stores/confirm.js'
import MapPinPicker from '../../components/map/MapPinPicker.vue'
import {
  DEFAULT_CENTER,
  DEFAULT_ZOOM,
  createStreetLayer,
  createSatelliteLayer,
  getPopIcon,
  getOdpIcon,
  getCustomerIcon,
  googleMapsUrl,
} from '../../lib/leafletHelpers.js'

const auth = useAuthStore()
const toast = useToastStore()
const confirmStore = useConfirmStore()

const canWrite = computed(() => ['superadmin', 'tenant_admin', 'operator'].includes(auth.role))

const loading = ref(false)
const pops = ref([])
const odps = ref([])
const customers = ref([])

const mapEl = ref(null)
const basemap = ref('street')
const showPanel = ref(true)
const panelTab = ref('odp') // 'odp' | 'unpinned' | 'layers'
const searchQuery = ref('')

const layersVisible = ref({
  pops: true,
  odps: true,
  customers: true,
  links: true,
})

// Pinning mode: null or { type: 'pop'|'odp'|'customer'|'new_odp', id?: number, label: string }
const pinMode = ref(null)
const draggingTarget = ref(null)

// ODP Modal
const showOdpModal = ref(false)
const savingOdp = ref(false)
const odpForm = ref(emptyOdpForm())

function emptyOdpForm() {
  return {
    id: null,
    name: '',
    popId: null,
    capacity: 8,
    status: 'Active',
    address: '',
    notes: '',
    lat: null,
    lng: null,
  }
}

let map = null
let streetLayer = null
let satelliteLayer = null
let popLayer = null
let odpLayer = null
let customerCluster = null
let linkLayer = null
let resizeObserver = null
const markerIndex = new Map() // key: `${type}:${id}` -> L.Marker

const hasCoords = (item) =>
  typeof item?.lat === 'number' && !Number.isNaN(item.lat) && typeof item?.lng === 'number' && !Number.isNaN(item.lng)

const stats = computed(() => ({
  popsTotal: pops.value.length,
  popsPinned: pops.value.filter(hasCoords).length,
  odpsTotal: odps.value.length,
  odpsPinned: odps.value.filter(hasCoords).length,
  custTotal: customers.value.length,
  custPinned: customers.value.filter(hasCoords).length,
}))

const unpinnedItems = computed(() => {
  const list = []
  for (const p of pops.value) {
    if (!hasCoords(p)) list.push({ type: 'pop', id: p.id, label: p.name, sub: `${p.cityName} • ${p.regionName}`, raw: p })
  }
  for (const o of odps.value) {
    if (!hasCoords(o)) list.push({ type: 'odp', id: o.id, label: o.name, sub: o.popName ? `POP: ${o.popName}` : 'Tanpa POP', raw: o })
  }
  for (const c of customers.value) {
    if (!hasCoords(c)) {
      list.push({
        type: 'customer',
        id: c.id,
        label: c.fullName || c.username,
        sub: `${c.username}${c.odpName ? ` • ODP: ${c.odpName}` : ''}`,
        raw: c,
      })
    }
  }
  return list
})

const searchResults = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return []
  const res = []
  for (const p of pops.value) {
    if (p.name.toLowerCase().includes(q) || p.cityName?.toLowerCase().includes(q)) {
      res.push({ type: 'pop', id: p.id, label: p.name, sub: `POP • ${p.cityName}`, item: p })
    }
  }
  for (const o of odps.value) {
    if (o.name.toLowerCase().includes(q) || o.address?.toLowerCase().includes(q)) {
      res.push({ type: 'odp', id: o.id, label: o.name, sub: `ODP • ${o.usedPorts}/${o.capacity} port`, item: o })
    }
  }
  for (const c of customers.value) {
    if (
      c.username.toLowerCase().includes(q) ||
      c.fullName?.toLowerCase().includes(q) ||
      c.address?.toLowerCase().includes(q)
    ) {
      res.push({
        type: 'customer',
        id: c.id,
        label: c.fullName || c.username,
        sub: `Customer • ${c.username}`,
        item: c,
      })
    }
  }
  return res.slice(0, 12)
})

const filteredOdps = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return odps.value
  return odps.value.filter(
    (o) =>
      o.name.toLowerCase().includes(q) ||
      o.popName?.toLowerCase().includes(q) ||
      o.address?.toLowerCase().includes(q)
  )
})

const popRefPoints = computed(() =>
  pops.value
    .filter(hasCoords)
    .map((p) => ({ lat: p.lat, lng: p.lng, label: `POP: ${p.name}`, color: '#2563eb' }))
)

async function loadData(fitAfter = false) {
  loading.value = true
  try {
    const data = await networkMapApi.getMapData()
    pops.value = data.pops || []
    odps.value = data.odps || []
    customers.value = data.customers || []
    renderMapLayers()
    if (fitAfter) fitAllBounds()
  } catch (err) {
    toast.error(err.message || 'Gagal memuat data peta')
  } finally {
    loading.value = false
  }
}

function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function buildPopupEl(type, item) {
  const wrap = document.createElement('div')
  wrap.className = 'min-w-[210px] text-xs text-slate-800 space-y-1.5'

  if (type === 'pop') {
    wrap.innerHTML = `
      <div class="flex items-center justify-between gap-2">
        <span class="px-1.5 py-0.5 rounded bg-blue-100 text-blue-700 font-bold text-[10px]">POP</span>
        <span class="text-[10px] text-slate-400 font-mono">${item.lat.toFixed(5)}, ${item.lng.toFixed(5)}</span>
      </div>
      <div class="font-bold text-sm text-slate-900">${escapeHtml(item.name)}</div>
      <div class="text-slate-500">${escapeHtml(item.cityName)}, ${escapeHtml(item.regionName)}</div>
      <div class="text-[11px] text-slate-600">OLT: <b>${item.oltCount}</b> • ODP: <b>${item.odpCount}</b></div>
    `
  } else if (type === 'odp') {
    const pct = item.capacity > 0 ? Math.min(100, Math.round((item.usedPorts / item.capacity) * 100)) : 0
    const statusCls =
      item.status === 'Active'
        ? 'bg-emerald-100 text-emerald-700'
        : item.status === 'Maintenance'
          ? 'bg-amber-100 text-amber-700'
          : 'bg-rose-100 text-rose-700'
    wrap.innerHTML = `
      <div class="flex items-center justify-between gap-2">
        <span class="px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-700 font-bold text-[10px]">ODP</span>
        <span class="px-1.5 py-0.5 rounded ${statusCls} font-semibold text-[10px]">${escapeHtml(item.status)}</span>
      </div>
      <div class="font-bold text-sm text-slate-900">${escapeHtml(item.name)}</div>
      <div class="text-slate-500">${item.popName ? `POP: ${escapeHtml(item.popName)}` : 'Belum terhubung POP'}</div>
      <div class="space-y-1 pt-0.5">
        <div class="flex justify-between text-[11px]"><span>Port Terpakai</span><b>${item.usedPorts} / ${item.capacity}</b></div>
        <div class="w-full h-1.5 bg-slate-200 rounded-full overflow-hidden">
          <div class="h-full ${pct >= 90 ? 'bg-rose-500' : pct >= 75 ? 'bg-amber-500' : 'bg-emerald-500'}" style="width:${pct}%"></div>
        </div>
      </div>
      ${item.address ? `<div class="text-[11px] text-slate-500">${escapeHtml(item.address)}</div>` : ''}
    `
  } else {
    const stCls =
      !item.enabled || item.customerStatus === 'Suspended'
        ? 'bg-slate-200 text-slate-700'
        : item.customerStatus === 'Isolated'
          ? 'bg-rose-100 text-rose-700'
          : 'bg-emerald-100 text-emerald-700'
    wrap.innerHTML = `
      <div class="flex items-center justify-between gap-2">
        <span class="px-1.5 py-0.5 rounded bg-cyan-100 text-cyan-700 font-bold text-[10px]">CUSTOMER</span>
        <span class="px-1.5 py-0.5 rounded ${stCls} font-semibold text-[10px]">${escapeHtml(item.customerStatus)}</span>
      </div>
      <div class="font-bold text-sm text-slate-900">${escapeHtml(item.fullName || item.username)}</div>
      <div class="text-[11px] text-slate-500 font-mono">CID: ${escapeHtml(item.username)}${item.profile ? ` • ${escapeHtml(item.profile)}` : ''}</div>
      ${item.odpName ? `<div class="text-[11px] text-slate-600">ODP: <b>${escapeHtml(item.odpName)}</b></div>` : ''}
      ${item.address ? `<div class="text-[11px] text-slate-500">${escapeHtml(item.address)}</div>` : ''}
    `
  }

  const actions = document.createElement('div')
  actions.className = 'flex flex-wrap gap-1.5 pt-2 border-t border-slate-200 mt-1.5'

  const routeLink = document.createElement('a')
  routeLink.href = googleMapsUrl(item.lat, item.lng)
  routeLink.target = '_blank'
  routeLink.rel = 'noopener noreferrer'
  routeLink.className = 'px-2 py-1 rounded bg-slate-100 hover:bg-slate-200 text-slate-700 text-[11px] font-medium no-underline'
  routeLink.textContent = 'Rute Maps'
  actions.appendChild(routeLink)

  if (canWrite.value) {
    if (type === 'odp') {
      const editBtn = document.createElement('button')
      editBtn.type = 'button'
      editBtn.className = 'px-2 py-1 rounded bg-sky-50 hover:bg-sky-100 text-sky-700 text-[11px] font-medium cursor-pointer'
      editBtn.textContent = 'Edit'
      editBtn.onclick = () => openEditOdp(item)
      actions.appendChild(editBtn)
    }

    const dragBtn = document.createElement('button')
    dragBtn.type = 'button'
    dragBtn.className = 'px-2 py-1 rounded bg-amber-50 hover:bg-amber-100 text-amber-700 text-[11px] font-medium cursor-pointer'
    dragBtn.textContent = 'Geser Titik'
    dragBtn.onclick = () => enableMarkerDrag(type, item)
    actions.appendChild(dragBtn)
  }

  wrap.appendChild(actions)
  return wrap
}

function enableMarkerDrag(type, item) {
  const marker = markerIndex.get(`${type}:${item.id}`)
  if (!marker) return
  marker.closePopup()
  marker.dragging?.enable()
  draggingTarget.value = { type, id: item.id, label: item.name || item.fullName || item.username }
  toast.info(`Mode geser aktif untuk "${draggingTarget.value.label}". Tarik marker lalu lepas untuk menyimpan.`)
}

async function saveDraggedCoords(type, id, lat, lng) {
  const rLat = Number(lat.toFixed(6))
  const rLng = Number(lng.toFixed(6))
  try {
    if (type === 'pop') {
      await oltApi.updateHierarchyNodeCoords('pops', id, { lat: rLat, lng: rLng })
    } else if (type === 'odp') {
      await networkMapApi.updateODPCoords(id, { lat: rLat, lng: rLng })
    } else if (type === 'customer') {
      await networkMapApi.updateCustomerCoords(id, { lat: rLat, lng: rLng })
    }
    toast.success('Koordinat berhasil diperbarui')
    draggingTarget.value = null
    await loadData(false)
  } catch (err) {
    toast.error(err.message || 'Gagal menyimpan koordinat')
    await loadData(false)
  }
}

function renderMapLayers() {
  if (!map) return
  popLayer.clearLayers()
  odpLayer.clearLayers()
  customerCluster.clearLayers()
  linkLayer.clearLayers()
  markerIndex.clear()

  const popMap = new Map()
  const odpMap = new Map()

  for (const p of pops.value) {
    if (hasCoords(p)) {
      popMap.set(p.id, p)
      const m = L.marker([p.lat, p.lng], { icon: getPopIcon(), draggable: false })
      m.bindPopup(() => buildPopupEl('pop', p))
      m.bindTooltip(`POP: ${escapeHtml(p.name)}`, { direction: 'top' })
      m.on('dragend', () => {
        const pos = m.getLatLng()
        m.dragging?.disable()
        saveDraggedCoords('pop', p.id, pos.lat, pos.lng)
      })
      m.addTo(popLayer)
      markerIndex.set(`pop:${p.id}`, m)
    }
  }

  for (const o of odps.value) {
    if (hasCoords(o)) {
      odpMap.set(o.id, o)
      const m = L.marker([o.lat, o.lng], { icon: getOdpIcon(o), draggable: false })
      m.bindPopup(() => buildPopupEl('odp', o))
      m.bindTooltip(`ODP: ${escapeHtml(o.name)} (${escapeHtml(o.usedPorts)}/${escapeHtml(o.capacity)})`, { direction: 'top' })
      m.on('dragend', () => {
        const pos = m.getLatLng()
        m.dragging?.disable()
        saveDraggedCoords('odp', o.id, pos.lat, pos.lng)
      })
      m.addTo(odpLayer)
      markerIndex.set(`odp:${o.id}`, m)

      if (o.popId && popMap.has(o.popId)) {
        const parentPop = popMap.get(o.popId)
        L.polyline(
          [
            [parentPop.lat, parentPop.lng],
            [o.lat, o.lng],
          ],
          { color: '#6366f1', weight: 2.5, opacity: 0.7, dashArray: '6, 6' }
        ).addTo(linkLayer)
      }
    }
  }

  for (const c of customers.value) {
    if (hasCoords(c)) {
      const m = L.marker([c.lat, c.lng], { icon: getCustomerIcon(c), draggable: false })
      m.bindPopup(() => buildPopupEl('customer', c))
      m.bindTooltip(escapeHtml(c.fullName || c.username), { direction: 'top' })
      m.on('dragend', () => {
        const pos = m.getLatLng()
        m.dragging?.disable()
        saveDraggedCoords('customer', c.id, pos.lat, pos.lng)
      })
      customerCluster.addLayer(m)
      markerIndex.set(`customer:${c.id}`, m)

      if (c.odpId && odpMap.has(c.odpId)) {
        const parentOdp = odpMap.get(c.odpId)
        L.polyline(
          [
            [parentOdp.lat, parentOdp.lng],
            [c.lat, c.lng],
          ],
          { color: '#009CDC', weight: 1.8, opacity: 0.65 }
        ).addTo(linkLayer)
      }
    }
  }

  syncLayerVisibility()
}

function syncLayerVisibility() {
  if (!map) return
  const toggle = (layer, visible) => {
    if (visible && !map.hasLayer(layer)) map.addLayer(layer)
    if (!visible && map.hasLayer(layer)) map.removeLayer(layer)
  }
  toggle(popLayer, layersVisible.value.pops)
  toggle(odpLayer, layersVisible.value.odps)
  toggle(customerCluster, layersVisible.value.customers)
  toggle(linkLayer, layersVisible.value.links)
}

watch(layersVisible, syncLayerVisibility, { deep: true })

function fitAllBounds() {
  if (!map) return
  const pts = []
  for (const p of pops.value) if (hasCoords(p)) pts.push([p.lat, p.lng])
  for (const o of odps.value) if (hasCoords(o)) pts.push([o.lat, o.lng])
  for (const c of customers.value) if (hasCoords(c)) pts.push([c.lat, c.lng])
  if (pts.length > 0) {
    map.fitBounds(L.latLngBounds(pts), { padding: [40, 40], maxZoom: 16 })
  }
}

function focusItem(type, item) {
  if (!hasCoords(item)) {
    if (canWrite.value) {
      startPinMode({ type, id: item.id, label: item.name || item.fullName || item.username })
    } else {
      toast.info('Titik ini belum memiliki koordinat')
    }
    return
  }
  searchQuery.value = ''
  const marker = markerIndex.get(`${type}:${item.id}`)
  if (type === 'customer' && customerCluster && marker) {
    customerCluster.zoomToShowLayer(marker, () => {
      marker.openPopup()
    })
  } else if (map) {
    map.setView([item.lat, item.lng], 17)
    marker?.openPopup()
  }
}

function startPinMode(target) {
  pinMode.value = target
  searchQuery.value = ''
}

function cancelPinMode() {
  pinMode.value = null
}

async function onMapClick(e) {
  if (!pinMode.value || !canWrite.value) return
  const { lat, lng } = e.latlng
  const rLat = Number(lat.toFixed(6))
  const rLng = Number(lng.toFixed(6))
  const target = pinMode.value
  pinMode.value = null

  if (target.type === 'new_odp') {
    odpForm.value = { ...emptyOdpForm(), lat: rLat, lng: rLng }
    showOdpModal.value = true
    return
  }

  await saveDraggedCoords(target.type, target.id, rLat, rLng)
}

function openCreateOdp() {
  odpForm.value = emptyOdpForm()
  showOdpModal.value = true
}

function openEditOdp(odp) {
  odpForm.value = {
    id: odp.id,
    name: odp.name,
    popId: odp.popId || null,
    capacity: odp.capacity || 8,
    status: odp.status || 'Active',
    address: odp.address || '',
    notes: odp.notes || '',
    lat: odp.lat ?? null,
    lng: odp.lng ?? null,
  }
  showOdpModal.value = true
}

async function saveOdp() {
  if (!odpForm.value.name.trim()) {
    toast.error('Nama ODP wajib diisi')
    return
  }
  savingOdp.value = true
  try {
    const payload = {
      name: odpForm.value.name.trim(),
      popId: odpForm.value.popId || null,
      capacity: Number(odpForm.value.capacity) || 8,
      status: odpForm.value.status,
      address: odpForm.value.address,
      notes: odpForm.value.notes,
      lat: odpForm.value.lat,
      lng: odpForm.value.lng,
    }
    if (odpForm.value.id) {
      await networkMapApi.updateODP(odpForm.value.id, payload)
      toast.success('ODP berhasil diperbarui')
    } else {
      await networkMapApi.createODP(payload)
      toast.success('ODP berhasil ditambahkan')
    }
    showOdpModal.value = false
    await loadData(false)
  } catch (err) {
    toast.error(err.message || 'Gagal menyimpan ODP')
  } finally {
    savingOdp.value = false
  }
}

async function deleteOdp(odp) {
  const ok = await confirmStore.ask({
    title: 'Hapus ODP',
    message: `Hapus ODP "${odp.name}"? Customer yang terhubung tidak akan terhapus, hanya dilepas relasinya.`,
    confirmText: 'Hapus',
    variant: 'danger',
  })
  if (!ok) return
  try {
    await networkMapApi.deleteODP(odp.id)
    toast.success('ODP berhasil dihapus')
    await loadData(false)
  } catch (err) {
    toast.error(err.message || 'Gagal menghapus ODP')
  }
}

function toggleBasemap() {
  if (!map) return
  if (basemap.value === 'street') {
    map.removeLayer(streetLayer)
    satelliteLayer.addTo(map)
    basemap.value = 'satellite'
  } else {
    map.removeLayer(satelliteLayer)
    streetLayer.addTo(map)
    basemap.value = 'street'
  }
}

function locateMe() {
  if (!navigator.geolocation || !map) return
  navigator.geolocation.getCurrentPosition(
    (pos) => {
      map.setView([pos.coords.latitude, pos.coords.longitude], 16)
    },
    () => toast.error('Gagal mendapatkan lokasi GPS')
  )
}

onMounted(async () => {
  await nextTick()
  if (!mapEl.value) return

  map = L.map(mapEl.value, {
    center: DEFAULT_CENTER,
    zoom: DEFAULT_ZOOM,
  })
  streetLayer = createStreetLayer().addTo(map)
  satelliteLayer = createSatelliteLayer()

  linkLayer = L.layerGroup().addTo(map)
  popLayer = L.layerGroup().addTo(map)
  odpLayer = L.layerGroup().addTo(map)
  customerCluster = L.markerClusterGroup({
    maxClusterRadius: 45,
    spiderfyOnMaxZoom: true,
    showCoverageOnHover: false,
  }).addTo(map)

  map.on('click', onMapClick)

  resizeObserver = new ResizeObserver(() => map?.invalidateSize())
  resizeObserver.observe(mapEl.value)

  await loadData(true)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  if (map) {
    map.remove()
    map = null
  }
})
</script>

<template>
  <div class="flex flex-col h-[calc(100vh-5.5rem)] min-h-[540px] gap-3">
    <!-- Top Bar -->
    <div class="flex flex-wrap items-center justify-between gap-3 bg-white dark:bg-[#161E2E] border border-slate-200 dark:border-slate-700/60 rounded-xl px-4 py-3">
      <div class="flex items-center gap-3">
        <div class="w-9 h-9 rounded-lg bg-[#009CDC]/10 text-[#009CDC] flex items-center justify-center">
          <MapPin class="w-5 h-5" />
        </div>
        <div>
          <h1 class="text-base font-bold text-slate-900 dark:text-white leading-tight">Peta Jaringan FTTx</h1>
          <div class="flex flex-wrap items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">
            <span>POP: <b class="text-slate-700 dark:text-slate-200">{{ stats.popsPinned }}/{{ stats.popsTotal }}</b></span>
            <span>•</span>
            <span>ODP: <b class="text-slate-700 dark:text-slate-200">{{ stats.odpsPinned }}/{{ stats.odpsTotal }}</b></span>
            <span>•</span>
            <span>Customer: <b class="text-slate-700 dark:text-slate-200">{{ stats.custPinned }}/{{ stats.custTotal }}</b></span>
          </div>
        </div>
      </div>

      <!-- Search + Actions -->
      <div class="flex flex-wrap items-center gap-2 flex-1 justify-end">
        <div class="relative w-full sm:w-64">
          <Search class="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari POP, ODP, atau Customer..."
            class="w-full pl-8 pr-7 py-1.5 text-xs rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 text-slate-800 dark:text-slate-100 outline-none focus:border-[#009CDC]"
          />
          <button
            v-if="searchQuery"
            @click="searchQuery = ''"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 cursor-pointer"
          >
            <X class="w-3.5 h-3.5" />
          </button>

          <!-- Search dropdown -->
          <div
            v-if="searchResults.length > 0"
            class="absolute left-0 right-0 top-full mt-1 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 rounded-lg shadow-lg z-[1000] max-h-64 overflow-y-auto divide-y divide-slate-100 dark:divide-slate-800"
          >
            <button
              v-for="r in searchResults"
              :key="`${r.type}-${r.id}`"
              @click="focusItem(r.type, r.item)"
              class="w-full text-left px-3 py-2 hover:bg-slate-50 dark:hover:bg-slate-800 flex items-center justify-between gap-2 cursor-pointer"
            >
              <div class="min-w-0">
                <div class="text-xs font-semibold text-slate-800 dark:text-slate-100 truncate">{{ r.label }}</div>
                <div class="text-[11px] text-slate-500 truncate">{{ r.sub }}</div>
              </div>
              <span
                class="text-[10px] px-1.5 py-0.5 rounded shrink-0"
                :class="hasCoords(r.item) ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-700'"
              >
                {{ hasCoords(r.item) ? 'Lihat' : 'Belum Titik' }}
              </span>
            </button>
          </div>
        </div>

        <button
          v-if="canWrite"
          @click="startPinMode({ type: 'new_odp', label: 'ODP Baru' })"
          class="px-3 py-1.5 rounded-lg bg-[#009CDC] hover:bg-[#0088c2] text-white text-xs font-medium flex items-center gap-1.5 cursor-pointer"
        >
          <Plus class="w-3.5 h-3.5" />
          Titikkan ODP
        </button>

        <button
          @click="showPanel = !showPanel"
          class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-700 dark:text-slate-200 text-xs font-medium flex items-center gap-1.5 hover:bg-slate-50 cursor-pointer"
        >
          <PanelRightClose v-if="showPanel" class="w-3.5 h-3.5" />
          <PanelRightOpen v-else class="w-3.5 h-3.5" />
          Panel
        </button>
      </div>
    </div>

    <!-- Active Pin Mode Banner -->
    <div
      v-if="pinMode"
      class="flex items-center justify-between gap-3 px-4 py-2 rounded-lg bg-sky-50 dark:bg-sky-950/50 border border-sky-200 dark:border-sky-800 text-sky-800 dark:text-sky-200 text-xs"
    >
      <div class="flex items-center gap-2">
        <MapPin class="w-4 h-4 text-[#009CDC] animate-bounce" />
        <span>Mode Penitikan aktif: Klik lokasi di peta untuk memasang <b>{{ pinMode.label }}</b>.</span>
      </div>
      <button @click="cancelPinMode" class="px-2 py-1 rounded bg-white dark:bg-slate-800 border border-sky-200 text-xs font-medium cursor-pointer">
        Batal
      </button>
    </div>

    <!-- Map + Side Panel -->
    <div class="flex-1 flex gap-3 min-h-0">
      <!-- Map Container -->
      <div class="relative flex-1 rounded-xl overflow-hidden border border-slate-200 dark:border-slate-700/60 bg-slate-100 dark:bg-slate-900">
        <div ref="mapEl" class="w-full h-full z-0" :class="{ 'cursor-crosshair': !!pinMode }"></div>

        <!-- Floating Map Controls -->
        <div class="absolute top-3 right-3 z-[400] flex flex-col gap-1.5">
          <button
            @click="toggleBasemap"
            class="px-2.5 py-1.5 rounded-lg bg-white/95 dark:bg-slate-800/95 text-slate-700 dark:text-slate-200 text-xs font-medium shadow border border-slate-200 dark:border-slate-700 hover:bg-slate-50 flex items-center gap-1.5 cursor-pointer"
          >
            <Layers class="w-3.5 h-3.5 text-[#009CDC]" />
            {{ basemap === 'street' ? 'Satellite' : 'Street' }}
          </button>
          <button
            @click="locateMe"
            class="px-2.5 py-1.5 rounded-lg bg-white/95 dark:bg-slate-800/95 text-slate-700 dark:text-slate-200 text-xs font-medium shadow border border-slate-200 dark:border-slate-700 hover:bg-slate-50 flex items-center gap-1.5 cursor-pointer"
          >
            <LocateFixed class="w-3.5 h-3.5 text-emerald-600" />
            Lokasi Saya
          </button>
          <button
            @click="fitAllBounds"
            class="px-2.5 py-1.5 rounded-lg bg-white/95 dark:bg-slate-800/95 text-slate-700 dark:text-slate-200 text-xs font-medium shadow border border-slate-200 dark:border-slate-700 hover:bg-slate-50 flex items-center gap-1.5 cursor-pointer"
          >
            <Maximize2 class="w-3.5 h-3.5 text-indigo-600" />
            Fit Semua
          </button>
        </div>

        <!-- Legend -->
        <div class="absolute bottom-3 left-3 z-[400] bg-white/95 dark:bg-slate-800/95 border border-slate-200 dark:border-slate-700 rounded-lg px-3 py-2 text-[11px] text-slate-600 dark:text-slate-300 shadow flex flex-wrap items-center gap-3">
          <span class="flex items-center gap-1.5"><span class="w-3 h-3 rounded bg-blue-600 inline-block"></span> POP</span>
          <span class="flex items-center gap-1.5"><span class="w-3 h-3 rounded bg-emerald-500 inline-block"></span> ODP Active</span>
          <span class="flex items-center gap-1.5"><span class="w-3 h-3 rounded bg-amber-500 inline-block"></span> ODP ≥75% / Maint</span>
          <span class="flex items-center gap-1.5"><span class="w-3 h-3 rounded bg-rose-500 inline-block"></span> ODP Full / Isolir</span>
          <span class="flex items-center gap-1.5"><span class="w-2.5 h-2.5 rounded-full bg-emerald-500 inline-block"></span> Cust Active</span>
        </div>
      </div>

      <!-- Side Panel -->
      <div
        v-if="showPanel"
        class="w-80 shrink-0 bg-white dark:bg-[#161E2E] border border-slate-200 dark:border-slate-700/60 rounded-xl flex flex-col overflow-hidden"
      >
        <div class="grid grid-cols-3 border-b border-slate-200 dark:border-slate-700/60 text-xs font-medium">
          <button
            @click="panelTab = 'odp'"
            class="py-2.5 text-center border-b-2 transition-colors cursor-pointer"
            :class="panelTab === 'odp' ? 'border-[#009CDC] text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-700'"
          >
            ODP ({{ odps.length }})
          </button>
          <button
            @click="panelTab = 'unpinned'"
            class="py-2.5 text-center border-b-2 transition-colors cursor-pointer"
            :class="panelTab === 'unpinned' ? 'border-[#009CDC] text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-700'"
          >
            Belum ({{ unpinnedItems.length }})
          </button>
          <button
            @click="panelTab = 'layers'"
            class="py-2.5 text-center border-b-2 transition-colors cursor-pointer"
            :class="panelTab === 'layers' ? 'border-[#009CDC] text-[#009CDC]' : 'border-transparent text-slate-500 hover:text-slate-700'"
          >
            Layer
          </button>
        </div>

        <!-- Tab: ODP List -->
        <div v-if="panelTab === 'odp'" class="flex-1 overflow-y-auto p-3 space-y-2">
          <button
            v-if="canWrite"
            @click="openCreateOdp"
            class="w-full py-2 rounded-lg border border-dashed border-[#009CDC] text-[#009CDC] hover:bg-[#009CDC]/5 text-xs font-medium flex items-center justify-center gap-1.5 cursor-pointer"
          >
            <Plus class="w-3.5 h-3.5" />
            Tambah ODP via Form
          </button>

          <div v-if="filteredOdps.length === 0" class="text-center py-8 text-xs text-slate-400">
            Belum ada data ODP.
          </div>

          <div
            v-for="o in filteredOdps"
            :key="o.id"
            class="p-2.5 rounded-lg border border-slate-200 dark:border-slate-700/60 hover:border-[#009CDC]/50 transition-colors space-y-1.5"
          >
            <div class="flex items-start justify-between gap-2">
              <button @click="focusItem('odp', o)" class="text-left min-w-0 flex-1 cursor-pointer">
                <div class="text-xs font-bold text-slate-800 dark:text-slate-100 truncate">{{ o.name }}</div>
                <div class="text-[11px] text-slate-500 truncate">{{ o.popName ? `POP: ${o.popName}` : 'Tanpa POP' }}</div>
              </button>
              <span
                class="text-[10px] px-1.5 py-0.5 rounded font-semibold shrink-0"
                :class="o.status === 'Active' ? 'bg-emerald-50 text-emerald-700' : o.status === 'Maintenance' ? 'bg-amber-50 text-amber-700' : 'bg-rose-50 text-rose-700'"
              >
                {{ o.status }}
              </span>
            </div>

            <div class="space-y-1">
              <div class="flex justify-between text-[11px] text-slate-500">
                <span>Port Terpakai</span>
                <span class="font-semibold text-slate-700 dark:text-slate-200">{{ o.usedPorts }} / {{ o.capacity }}</span>
              </div>
              <div class="w-full h-1.5 bg-slate-100 dark:bg-slate-800 rounded-full overflow-hidden">
                <div
                  class="h-full transition-all"
                  :class="o.usedPorts >= o.capacity ? 'bg-rose-500' : o.usedPorts / o.capacity >= 0.75 ? 'bg-amber-500' : 'bg-emerald-500'"
                  :style="{ width: `${Math.min(100, Math.round((o.usedPorts / (o.capacity || 1)) * 100))}%` }"
                ></div>
              </div>
            </div>

            <div class="flex items-center justify-between pt-1">
              <span class="text-[10px] font-mono text-slate-400">
                {{ hasCoords(o) ? `${o.lat.toFixed(4)}, ${o.lng.toFixed(4)}` : 'Belum dititikkan' }}
              </span>
              <div v-if="canWrite" class="flex items-center gap-1">
                <button
                  v-if="!hasCoords(o)"
                  @click="startPinMode({ type: 'odp', id: o.id, label: `ODP ${o.name}` })"
                  class="p-1 rounded text-[#009CDC] hover:bg-sky-50 cursor-pointer"
                  title="Titikkan di peta"
                >
                  <MapPin class="w-3.5 h-3.5" />
                </button>
                <button @click="openEditOdp(o)" class="p-1 rounded text-slate-500 hover:bg-slate-100 cursor-pointer" title="Edit ODP">
                  <Edit3 class="w-3.5 h-3.5" />
                </button>
                <button @click="deleteOdp(o)" class="p-1 rounded text-rose-500 hover:bg-rose-50 cursor-pointer" title="Hapus ODP">
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Tab: Unpinned -->
        <div v-else-if="panelTab === 'unpinned'" class="flex-1 overflow-y-auto p-3 space-y-2">
          <div v-if="unpinnedItems.length === 0" class="text-center py-8 text-xs text-emerald-600">
            Semua POP, ODP, dan Customer sudah memiliki titik koordinat!
          </div>
          <div
            v-for="u in unpinnedItems"
            :key="`${u.type}-${u.id}`"
            class="p-2.5 rounded-lg border border-slate-200 dark:border-slate-700/60 flex items-center justify-between gap-2"
          >
            <div class="min-w-0">
              <div class="flex items-center gap-1.5">
                <span
                  class="text-[9px] font-bold px-1.5 py-0.5 rounded uppercase"
                  :class="u.type === 'pop' ? 'bg-blue-100 text-blue-700' : u.type === 'odp' ? 'bg-emerald-100 text-emerald-700' : 'bg-cyan-100 text-cyan-700'"
                >
                  {{ u.type }}
                </span>
                <span class="text-xs font-semibold text-slate-800 dark:text-slate-100 truncate">{{ u.label }}</span>
              </div>
              <div class="text-[11px] text-slate-500 truncate mt-0.5">{{ u.sub }}</div>
            </div>
            <button
              v-if="canWrite"
              @click="startPinMode({ type: u.type, id: u.id, label: `${u.type.toUpperCase()} ${u.label}` })"
              class="px-2 py-1 rounded bg-[#009CDC]/10 hover:bg-[#009CDC]/20 text-[#009CDC] text-[11px] font-medium shrink-0 cursor-pointer"
            >
              Titikkan
            </button>
          </div>
        </div>

        <!-- Tab: Layers -->
        <div v-else class="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
          <div class="font-semibold text-slate-700 dark:text-slate-200">Tampilkan Layer</div>
          <label class="flex items-center justify-between p-2 rounded-lg border border-slate-200 dark:border-slate-700/60 cursor-pointer">
            <span class="flex items-center gap-2"><Radio class="w-4 h-4 text-blue-600" /> POP ({{ stats.popsPinned }})</span>
            <input type="checkbox" v-model="layersVisible.pops" class="accent-[#009CDC]" />
          </label>
          <label class="flex items-center justify-between p-2 rounded-lg border border-slate-200 dark:border-slate-700/60 cursor-pointer">
            <span class="flex items-center gap-2"><Box class="w-4 h-4 text-emerald-600" /> ODP ({{ stats.odpsPinned }})</span>
            <input type="checkbox" v-model="layersVisible.odps" class="accent-[#009CDC]" />
          </label>
          <label class="flex items-center justify-between p-2 rounded-lg border border-slate-200 dark:border-slate-700/60 cursor-pointer">
            <span class="flex items-center gap-2"><Users class="w-4 h-4 text-cyan-600" /> Customer ({{ stats.custPinned }})</span>
            <input type="checkbox" v-model="layersVisible.customers" class="accent-[#009CDC]" />
          </label>
          <label class="flex items-center justify-between p-2 rounded-lg border border-slate-200 dark:border-slate-700/60 cursor-pointer">
            <span class="flex items-center gap-2"><GitBranch class="w-4 h-4 text-indigo-600" /> Garis Relasi POP → ODP → Customer</span>
            <input type="checkbox" v-model="layersVisible.links" class="accent-[#009CDC]" />
          </label>

          <div class="p-2.5 rounded-lg bg-slate-50 dark:bg-slate-800/60 text-[11px] text-slate-500 flex items-start gap-2">
            <AlertCircle class="w-4 h-4 shrink-0 text-slate-400 mt-0.5" />
            <span>Klik marker lalu pilih <b>Geser Titik</b> untuk memindahkan posisi dengan drag-and-drop.</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Modal ODP -->
    <div
      v-if="showOdpModal"
      class="fixed inset-0 z-[1100] bg-slate-900/50 backdrop-blur-xs flex items-center justify-center p-4"
    >
      <div class="bg-white dark:bg-[#161E2E] border border-slate-200 dark:border-slate-700 rounded-xl w-full max-w-xl max-h-[90vh] overflow-y-auto p-5 space-y-4">
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-700 pb-3">
          <h3 class="text-base font-bold text-slate-900 dark:text-white">
            {{ odpForm.id ? 'Edit ODP' : 'Tambah ODP Baru' }}
          </h3>
          <button @click="showOdpModal = false" class="text-slate-400 hover:text-slate-600 cursor-pointer">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
          <div>
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">Nama / Kode ODP *</label>
            <input
              v-model="odpForm.name"
              type="text"
              placeholder="cth: ODP-KLM-01"
              class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-lg px-3 py-2"
            />
          </div>
          <div>
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">POP Induk</label>
            <select
              v-model="odpForm.popId"
              class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-lg px-3 py-2"
            >
              <option :value="null">-- Pilih POP --</option>
              <option v-for="p in pops" :key="p.id" :value="p.id">{{ p.name }} ({{ p.cityName }})</option>
            </select>
          </div>
          <div>
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">Kapasitas Port</label>
            <input
              v-model.number="odpForm.capacity"
              type="number"
              min="1"
              class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-lg px-3 py-2"
            />
          </div>
          <div>
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">Status</label>
            <select
              v-model="odpForm.status"
              class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-lg px-3 py-2"
            >
              <option value="Active">Active</option>
              <option value="Maintenance">Maintenance</option>
              <option value="Full">Full</option>
            </select>
          </div>
          <div class="sm:col-span-2">
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">Alamat / Patokan Lokasi</label>
            <input
              v-model="odpForm.address"
              type="text"
              placeholder="cth: Tiang PLN depan Gang Mawar"
              class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-lg px-3 py-2"
            />
          </div>
          <div class="sm:col-span-2">
            <label class="block font-medium text-slate-700 dark:text-slate-300 mb-1">Titik Lokasi ODP</label>
            <MapPinPicker
              v-model:lat="odpForm.lat"
              v-model:lng="odpForm.lng"
              pin-label="ODP"
              pin-color="#10b981"
              :reference-points="popRefPoints"
              height="220px"
            />
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-3 border-t border-slate-200 dark:border-slate-700">
          <button
            @click="showOdpModal = false"
            class="px-4 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium cursor-pointer"
          >
            Batal
          </button>
          <button
            @click="saveOdp"
            :disabled="savingOdp"
            class="px-4 py-2 rounded-lg bg-[#009CDC] hover:bg-[#0088c2] text-white text-xs font-medium disabled:opacity-50 cursor-pointer"
          >
            {{ savingOdp ? 'Menyimpan...' : 'Simpan ODP' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
