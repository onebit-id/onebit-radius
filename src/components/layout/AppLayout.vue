<script setup>
import { ref, watch, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import Topbar from './Topbar.vue'
import Sidebar from './Sidebar.vue'

const route = useRoute()
const isDesktop = ref(typeof window !== 'undefined' ? window.innerWidth >= 1024 : true)
const sidebarOpen = ref(isDesktop.value)

function handleResize() {
  const desktop = window.innerWidth >= 1024
  if (desktop !== isDesktop.value) {
    isDesktop.value = desktop
    sidebarOpen.value = desktop
  }
}

onMounted(() => window.addEventListener('resize', handleResize))
onUnmounted(() => window.removeEventListener('resize', handleResize))

watch(
  () => route.path,
  () => {
    if (!isDesktop.value) {
      sidebarOpen.value = false
    }
  }
)
</script>

<template>
  <div class="h-screen overflow-hidden flex flex-col bg-[#F8FAFC] transition-colors">
    <Topbar @toggle-sidebar="sidebarOpen = !sidebarOpen" />
    <div class="flex flex-1 min-h-0 relative">
      <!-- Mobile backdrop -->
      <Transition
        enter-active-class="transition-opacity duration-200"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition-opacity duration-150"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div
          v-if="sidebarOpen && !isDesktop"
          class="fixed inset-0 z-40 bg-black/40 backdrop-blur-xs lg:hidden"
          @click="sidebarOpen = false"
        />
      </Transition>

      <!-- Sidebar (drawer on mobile, collapsible rail on desktop) -->
      <Sidebar
        v-show="sidebarOpen"
        :is-mobile="!isDesktop"
        @close="sidebarOpen = false"
      />

      <main class="flex-1 min-w-0 overflow-y-auto p-4 sm:p-6 transition-colors">
        <router-view />
      </main>
    </div>
  </div>
</template>
