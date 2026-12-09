<script setup>
import { computed } from 'vue'
import { useAuthStore } from '../../stores/auth.js'
import AppLayout from './AppLayout.vue'
import LandingView from '../../views/public/LandingView.vue'

const ALL_ROLES = ['superadmin', 'tenant_admin', 'operator', 'viewer']
const auth = useAuthStore()
const isAdmin = computed(() => auth.isAuthenticated && ALL_ROLES.includes(auth.role))
</script>

<template>
  <AppLayout v-if="isAdmin" />
  <LandingView v-else />
</template>
