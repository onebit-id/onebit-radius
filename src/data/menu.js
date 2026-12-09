import { LayoutDashboard, Wifi, Users, Network, Server, UserCog, Building2, Ticket, Receipt, Activity, CreditCard, Shield, Radio, Router, MapPin, Landmark } from '@lucide/vue'

const ALL_ROLES = ['superadmin', 'tenant_admin', 'operator', 'viewer']
const ADMIN_ROLES = ['superadmin', 'tenant_admin']

export const menuGroups = [
  {
    title: 'Overview',
    items: [
      { label: 'Dashboard', to: '/', icon: LayoutDashboard, roles: ALL_ROLES },
    ],
  },
  {
    title: 'Layanan & Pelanggan',
    items: [
      { label: 'Data Pelanggan', to: '/pppoe-user', icon: Users, roles: ALL_ROLES },
      { label: 'Tagihan & Invoice', to: '/invoices', icon: Receipt, roles: ALL_ROLES },
      { label: 'Voucher Hotspot', to: '/hotspot-vouchers', icon: Ticket, roles: ALL_ROLES },
      { label: 'Paket Hotspot', to: '/hotspot-profile', icon: Wifi, roles: ALL_ROLES },
      { label: 'Paket Internet PPPoE', to: '/pppoe-profile', icon: Network, roles: ALL_ROLES },
    ],
  },
  {
    title: 'Jaringan & RADIUS',
    items: [
      { label: 'Sesi & Log RADIUS', to: '/radacct', icon: Activity, roles: ALL_ROLES },
      { label: 'Router NAS', to: '/nas', icon: Server, roles: ALL_ROLES },
      { label: 'VPN Tunnel', to: '/tunnel', icon: Shield, roles: ALL_ROLES },
      { label: 'IP Pool', to: '/ip-pool', icon: Network, roles: ALL_ROLES },
    ],
  },
  {
    title: 'FTTx & Perangkat',
    items: [
      { label: 'Peta Jaringan', to: '/network-map', icon: MapPin, roles: ALL_ROLES },
      { label: 'Manajemen OLT', to: '/olt', icon: Radio, roles: ALL_ROLES },
      { label: 'ACS TR-069', to: '/acs', icon: Router, roles: ALL_ROLES },
    ],
  },
  {
    title: 'Pengaturan',
    items: [
      { label: 'Payment Gateway', to: '/payment-gateways', icon: CreditCard, roles: ADMIN_ROLES },
      { label: 'Manage User', to: '/manage-user', icon: UserCog, roles: ADMIN_ROLES },
      { label: 'Tenants', to: '/tenants', icon: Building2, roles: ADMIN_ROLES },
      { label: 'Profil ISP', to: '/isp-settings', icon: Landmark, roles: ['superadmin'] },
    ],
  },
]

// Flat list export for backward compatibility
export const menuItems = menuGroups.flatMap((group) => group.items)
