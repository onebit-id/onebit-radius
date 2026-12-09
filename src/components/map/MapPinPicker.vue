<script setup>
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import L from 'leaflet'
import { LocateFixed, Layers, RotateCcw } from '@lucide/vue'
import {
  DEFAULT_CENTER,
  DEFAULT_ZOOM,
  createStreetLayer,
  createSatelliteLayer,
  makePinIcon,
} from '../../lib/leafletHelpers.js'

const props = defineProps({
  lat: { type: Number, default: null },
  lng: { type: Number, default: null },
  height: { type: String, default: '220px' },
  readonly: { type: Boolean, default: false },
  pinLabel: { type: String, default: 'Titik Lokasi' },
  pinColor: { type: String, default: '#009CDC' },
  referencePoints: { type: Array, default: () => [] },
})

const emit = defineEmits(['update:lat', 'update:lng'])

const mapContainer = ref(null)
const basemap = ref('street')
const locating = ref(false)
const localLat = ref(props.lat)
const localLng = ref(props.lng)

let map = null
let streetLayer = null
let satelliteLayer = null
let marker = null
let refGroup = null
let resizeObserver = null

function hasValidCoords(lat, lng) {
  return typeof lat === 'number' && !Number.isNaN(lat) && typeof lng === 'number' && !Number.isNaN(lng)
}

function setMarker(lat, lng, pan = false) {
  if (!map) return
  if (!hasValidCoords(lat, lng)) {
    if (marker) {
      map.removeLayer(marker)
      marker = null
    }
    return
  }

  const latLng = [lat, lng]
  if (!marker) {
    marker = L.marker(latLng, {
      draggable: !props.readonly,
      icon: makePinIcon({ color: props.pinColor, symbol: '📍', size: 28 }),
    }).addTo(map)
    if (!props.readonly) {
      marker.on('dragend', () => {
        const pos = marker.getLatLng()
        updateCoords(pos.lat, pos.lng)
      })
    }
  } else {
    marker.setLatLng(latLng)
  }

  if (pan) {
    map.setView(latLng, Math.max(map.getZoom(), 16))
  }
}

function renderReferencePoints() {
  if (!map || !refGroup) return
  refGroup.clearLayers()
  for (const pt of props.referencePoints || []) {
    if (!hasValidCoords(pt.lat, pt.lng)) continue
    L.circleMarker([pt.lat, pt.lng], {
      radius: 6,
      color: '#ffffff',
      weight: 2,
      fillColor: pt.color || '#6366f1',
      fillOpacity: 0.85,
    })
      // Pass a text node: Leaflet writes string tooltips with innerHTML.
      .bindTooltip(document.createTextNode(pt.label || 'Referensi'), { direction: 'top' })
      .addTo(refGroup)
  }
}

function updateCoords(lat, lng) {
  const rLat = Number(lat.toFixed(6))
  const rLng = Number(lng.toFixed(6))
  localLat.value = rLat
  localLng.value = rLng
  emit('update:lat', rLat)
  emit('update:lng', rLng)
}

function clearCoords() {
  localLat.value = null
  localLng.value = null
  emit('update:lat', null)
  emit('update:lng', null)
  setMarker(null, null)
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
  if (!navigator.geolocation) return
  locating.value = true
  navigator.geolocation.getCurrentPosition(
    (pos) => {
      locating.value = false
      const { latitude, longitude } = pos.coords
      updateCoords(latitude, longitude)
      setMarker(latitude, longitude, true)
    },
    () => {
      locating.value = false
    },
    { enableHighAccuracy: true, timeout: 8000 }
  )
}

function onManualInput() {
  const la = parseFloat(localLat.value)
  const ln = parseFloat(localLng.value)
  if (!Number.isNaN(la) && !Number.isNaN(ln) && la >= -90 && la <= 90 && ln >= -180 && ln <= 180) {
    emit('update:lat', la)
    emit('update:lng', ln)
    setMarker(la, ln, true)
  }
}

onMounted(async () => {
  await nextTick()
  if (!mapContainer.value) return

  const initCenter = hasValidCoords(props.lat, props.lng)
    ? [props.lat, props.lng]
    : (props.referencePoints?.[0] && hasValidCoords(props.referencePoints[0].lat, props.referencePoints[0].lng)
        ? [props.referencePoints[0].lat, props.referencePoints[0].lng]
        : DEFAULT_CENTER)

  const initZoom = hasValidCoords(props.lat, props.lng) ? 16 : DEFAULT_ZOOM

  map = L.map(mapContainer.value, {
    center: initCenter,
    zoom: initZoom,
    zoomControl: true,
  })

  streetLayer = createStreetLayer().addTo(map)
  satelliteLayer = createSatelliteLayer()
  refGroup = L.layerGroup().addTo(map)
  renderReferencePoints()

  if (hasValidCoords(props.lat, props.lng)) {
    setMarker(props.lat, props.lng, false)
  }

  if (!props.readonly) {
    map.on('click', (e) => {
      updateCoords(e.latlng.lat, e.latlng.lng)
      setMarker(e.latlng.lat, e.latlng.lng, false)
    })
  }

  resizeObserver = new ResizeObserver(() => {
    map?.invalidateSize()
  })
  resizeObserver.observe(mapContainer.value)
  setTimeout(() => map?.invalidateSize(), 150)
})

watch(
  () => [props.lat, props.lng],
  ([newLat, newLng]) => {
    localLat.value = newLat
    localLng.value = newLng
    setMarker(newLat, newLng, false)
  }
)

watch(
  () => props.referencePoints,
  () => renderReferencePoints(),
  { deep: true }
)

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  if (map) {
    map.remove()
    map = null
  }
})
</script>

<template>
  <div class="space-y-2">
    <div class="relative rounded-lg overflow-hidden border border-slate-200 dark:border-slate-700 bg-slate-100 dark:bg-slate-900">
      <div ref="mapContainer" :style="{ height }" class="w-full z-0"></div>

      <div class="absolute top-2 right-2 z-[400] flex items-center gap-1.5">
        <button
          type="button"
          @click="toggleBasemap"
          class="px-2.5 py-1.5 rounded-md bg-white/95 dark:bg-slate-800/95 text-slate-700 dark:text-slate-200 text-[11px] font-medium shadow border border-slate-200 dark:border-slate-700 hover:bg-slate-50 flex items-center gap-1 cursor-pointer"
          title="Ganti layer peta"
        >
          <Layers class="w-3.5 h-3.5 text-[#009CDC]" />
          {{ basemap === 'street' ? 'Satellite' : 'Street' }}
        </button>
        <button
          v-if="!readonly"
          type="button"
          @click="locateMe"
          :disabled="locating"
          class="px-2.5 py-1.5 rounded-md bg-white/95 dark:bg-slate-800/95 text-slate-700 dark:text-slate-200 text-[11px] font-medium shadow border border-slate-200 dark:border-slate-700 hover:bg-slate-50 flex items-center gap-1 cursor-pointer disabled:opacity-50"
          title="Gunakan lokasi GPS saat ini"
        >
          <LocateFixed class="w-3.5 h-3.5 text-emerald-600" />
          {{ locating ? 'Mencari...' : 'GPS' }}
        </button>
      </div>

      <div
        v-if="!readonly && !hasValidCoords(localLat, localLng)"
        class="absolute bottom-2 left-2 z-[400] px-2.5 py-1 rounded bg-slate-900/75 text-white text-[11px] pointer-events-none"
      >
        Klik pada peta untuk memasang titik {{ pinLabel }}
      </div>
    </div>

    <div class="grid grid-cols-2 sm:grid-cols-5 gap-2 items-center">
      <div class="sm:col-span-2">
        <input
          v-model.number="localLat"
          @change="onManualInput"
          :disabled="readonly"
          type="number"
          step="any"
          placeholder="Latitude (cth: -6.2088)"
          class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-md px-2.5 py-1.5 text-xs font-mono"
        />
      </div>
      <div class="sm:col-span-2">
        <input
          v-model.number="localLng"
          @change="onManualInput"
          :disabled="readonly"
          type="number"
          step="any"
          placeholder="Longitude (cth: 106.8456)"
          class="w-full border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 rounded-md px-2.5 py-1.5 text-xs font-mono"
        />
      </div>
      <button
        v-if="!readonly"
        type="button"
        @click="clearCoords"
        :disabled="!hasValidCoords(localLat, localLng)"
        class="px-2.5 py-1.5 rounded-md border border-slate-200 dark:border-slate-700 text-xs text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40 flex items-center justify-center gap-1 cursor-pointer"
      >
        <RotateCcw class="w-3.5 h-3.5" />
        Reset
      </button>
    </div>
  </div>
</template>
