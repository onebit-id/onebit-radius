import { createRouter, createWebHistory } from 'vue-router'
import RootSwitch from '../components/layout/RootSwitch.vue'
import CustomerLayout from '../components/layout/CustomerLayout.vue'
import DashboardView from '../views/dashboard/DashboardView.vue'
import PppoeProfileView from '../views/pppoe/PppoeProfileView.vue'
import PppoeUserView from '../views/pppoe/PppoeUserView.vue'
import HotspotProfileView from '../views/hotspot/HotspotProfileView.vue'
import HotspotVoucherView from '../views/hotspot/HotspotVoucherView.vue'
import IpPoolView from '../views/ippool/IpPoolView.vue'
import NasView from '../views/nas/NasView.vue'
import ManageUserView from '../views/admin/ManageUserView.vue'
import TenantView from '../views/tenants/TenantView.vue'
import TenantDetailView from '../views/tenants/TenantDetailView.vue'
import LoginView from '../views/auth/LoginView.vue'
import InvoicesView from '../views/billing/InvoicesView.vue'
import IsolatedLandingView from '../views/public/IsolatedLandingView.vue'
import LandingView from '../views/public/LandingView.vue'
import RadAcctView from '../views/radius/RadAcctView.vue'
import PaymentGatewaySettingsView from '../views/settings/PaymentGatewaySettingsView.vue'
import IspSettingsView from '../views/settings/IspSettingsView.vue'
import TunnelView from '../views/tunnel/TunnelView.vue'
import OltView from '../views/olt/OltView.vue'
import AcsView from '../views/acs/AcsView.vue'
import NetworkMapView from '../views/map/NetworkMapView.vue'

// Customer views
import CustomerLoginView from '../views/customer/CustomerLoginView.vue'
import CustomerDashboardView from '../views/customer/CustomerDashboardView.vue'
import CustomerInvoicesView from '../views/customer/CustomerInvoicesView.vue'

import { useAuthStore } from '../stores/auth.js'

const ALL_ROLES = ['superadmin', 'tenant_admin', 'operator', 'viewer']

export const isCustomerPortal =
  typeof window !== 'undefined' &&
  (window.__APP_MODE__ === 'customer' ||
    window.location.port === '8082' ||
    window.location.hostname.startsWith('customer') ||
    window.location.hostname.startsWith('pelanggan'))

const customerRoutes = [
  {
    path: '/login',
    alias: ['/customer/login', '/customer/auth/login'],
    name: 'customer-login',
    component: CustomerLoginView,
    meta: { public: true, title: 'Login Pelanggan' }
  },
  {
    path: '/isolated',
    name: 'isolated',
    component: IsolatedLandingView,
    meta: { public: true, title: 'Tagihan Tertunggak' }
  },
  {
    path: '/',
    component: CustomerLayout,
    meta: { roles: ['customer'] },
    children: [
      {
        path: '',
        name: 'customer-home',
        component: CustomerDashboardView,
        meta: { title: 'Dashboard Pelanggan', roles: ['customer'] }
      },
      {
        path: 'dashboard',
        alias: ['/customer/dashboard', '/customer'],
        name: 'customer-dashboard',
        component: CustomerDashboardView,
        meta: { title: 'Dashboard Pelanggan', roles: ['customer'] }
      },
      {
        path: 'invoices',
        alias: '/customer/invoices',
        name: 'customer-invoices',
        component: CustomerInvoicesView,
        meta: { title: 'Tagihan & Pembayaran', roles: ['customer'] }
      },
    ]
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/'
  }
]

const adminRoutes = [
  {
    path: '/welcome',
    name: 'landing',
    component: LandingView,
    meta: { public: true, title: 'Billing & RADIUS untuk ISP' }
  },
  {
    path: '/login',
    name: 'login',
    component: LoginView,
    meta: { public: true, title: 'Login Admin' }
  },
  {
    path: '/isolated',
    name: 'isolated',
    component: IsolatedLandingView,
    meta: { public: true, title: 'Info Isolir' }
  },
  {
    path: '/',
    component: RootSwitch,
    children: [
      { path: '', name: 'dashboard', component: DashboardView, meta: { title: 'Billing & RADIUS untuk ISP', roles: ALL_ROLES } },
      { path: 'invoices', name: 'invoices', component: InvoicesView, meta: { title: 'Tagihan & Invoice', roles: ALL_ROLES } },
      { path: 'hotspot-vouchers', name: 'hotspot-vouchers', component: HotspotVoucherView, meta: { title: 'Voucher Hotspot', roles: ALL_ROLES } },
      { path: 'hotspot-profile', name: 'hotspot-profile', component: HotspotProfileView, meta: { title: 'Paket Hotspot', roles: ALL_ROLES } },
      { path: 'radacct', name: 'radacct', component: RadAcctView, meta: { title: 'Sesi & Log RADIUS', roles: ALL_ROLES } },
      { path: 'pppoe-profile', name: 'pppoe-profile', component: PppoeProfileView, meta: { title: 'Paket Internet PPPoE', roles: ALL_ROLES } },
      { path: 'pppoe-user', name: 'pppoe-user', component: PppoeUserView, meta: { title: 'Data Pelanggan PPPoE', roles: ALL_ROLES } },
      { path: 'ip-pool', name: 'ip-pool', component: IpPoolView, meta: { title: 'IP Pool', roles: ALL_ROLES } },
      { path: 'nas', name: 'nas', component: NasView, meta: { title: 'NAS', roles: ALL_ROLES } },
      { path: 'tunnel', name: 'tunnel', component: TunnelView, meta: { title: 'VPN Tunnel & Port Forwarding', roles: ALL_ROLES } },
      { path: 'olt', name: 'olt', component: OltView, meta: { title: 'Manajemen OLT & FTTx', roles: ALL_ROLES } },
      { path: 'network-map', name: 'network-map', component: NetworkMapView, meta: { title: 'Peta Jaringan FTTx', roles: ALL_ROLES } },
      { path: 'acs', name: 'acs', component: AcsView, meta: { title: 'ACS TR-069 (GenieACS)', roles: ALL_ROLES } },
      { path: 'manage-user', name: 'manage-user', component: ManageUserView, meta: { title: 'Manage User', roles: ['superadmin', 'tenant_admin'] } },
      {
        path: 'tenants',
        name: 'tenants',
        component: TenantView,
        meta: { title: 'Tenants', roles: ['superadmin', 'tenant_admin'] },
        // Tenant users only ever see their own tenant: go straight to its detail page.
        beforeEnter: () => {
          const auth = useAuthStore()
          if (auth.role !== 'superadmin' && auth.tenantId) {
            return { name: 'tenant-detail', params: { id: auth.tenantId } }
          }
          return true
        },
      },
      { path: 'tenants/:id', name: 'tenant-detail', component: TenantDetailView, meta: { title: 'Detail Tenant', roles: ['superadmin', 'tenant_admin'] } },
      { path: 'payment-gateways', name: 'payment-gateways', component: PaymentGatewaySettingsView, meta: { title: 'Payment Gateway', roles: ['superadmin', 'tenant_admin'] } },
      { path: 'isp-settings', name: 'isp-settings', component: IspSettingsView, meta: { title: 'Profil ISP', roles: ['superadmin'] } },
    ]
  },
  {
    path: '/customer/:pathMatch(.*)*',
    beforeEnter: (to) => {
      const targetPort = '8082'
      const targetPath = to.fullPath.replace(/^\/customer/, '') || '/'
      window.location.href = `${window.location.protocol}//${window.location.hostname}:${targetPort}${targetPath}`
      return false
    }
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/'
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes: isCustomerPortal ? customerRoutes : adminRoutes,
})

router.beforeEach((to) => {
  const auth = useAuthStore()

  if (isCustomerPortal) {
    if (to.meta.public) {
      if (auth.isAuthenticated && auth.role === 'customer') {
        if (to.name === 'customer-login' || to.path === '/login') {
          return '/'
        }
      }
      return true
    }

    if (!auth.isAuthenticated || auth.role !== 'customer') {
      return '/login'
    }

    return true
  }

  // Admin Portal
  if (to.meta.public) {
    if (auth.isAuthenticated && ALL_ROLES.includes(auth.role)) {
      if (to.name === 'login' || to.name === 'landing') return '/'
    }
    return true
  }

  if (!auth.isAuthenticated || !ALL_ROLES.includes(auth.role)) {
    // Guests opening the root URL see the public landing page directly at '/'.
    if (to.path === '/') return true
    return '/login'
  }

  if (to.meta.roles && !to.meta.roles.includes(auth.role)) {
    return '/'
  }

  return true
})

router.afterEach((to) => {
  const prefix = isCustomerPortal ? 'Portal Pelanggan' : 'ONEBIT RADIUS'
  if (!isCustomerPortal && to.path === '/') {
    const auth = useAuthStore()
    if (auth.isAuthenticated && ALL_ROLES.includes(auth.role)) {
      document.title = `Dashboard - ${prefix}`
      return
    }
  }
  document.title = to.meta.title ? `${to.meta.title} - ${prefix}` : prefix
})

export default router
