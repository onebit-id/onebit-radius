# OneBit Radius

Sistem manajemen ISP, **RADIUS server**, dan **billing multi-tenant** berbasis web dengan dukungan layanan **PPPoE**, **Hotspot Voucher**, integrasi router **MikroTik**, **Payment Gateway**, dan notifikasi **WhatsApp**.

---

## Arsitektur & Service

Didefinisikan di `docker-compose.yml`:

| Service | Teknologi | Port | Deskripsi |
| --- | --- | --- | --- |
| `web` | Vue 3 + Vite + Nginx | `8080` | Portal Admin & Operator |
| `customer-web` | Vue 3 + Vite + Nginx | `8082` (`CUSTOMER_PORT`) | Portal Self-Service Pelanggan & Halaman Isolir |
| `backend` | Go (`chi/v5`, `pgx/v5`, JWT) | `8081` → `8080` | REST API, Billing Scheduler, Payment Gateway, WhatsApp |
| `goradius` | Go (`layeh.com/radius`, `pgx/v5`) | `1812/udp`, `1813/udp` | RADIUS Auth (MS-CHAPv2/CHAP/PAP) & Accounting (`radacct`) |
| `postgres` | PostgreSQL 16 Alpine | `5432` (internal) | Database utama bersama |

---

## Fitur Utama

- **Multi-Tenant & RBAC**:
  - Role admin: `superadmin` (dengan tenant switcher global), `tenant_admin`, `operator`, dan `viewer` (read-only).
  - Pengaturan profil & branding per tenant (nama brand, logo, alamat, kontak, NPWP, global PPPoE password).
- **Manajemen PPPoE & MikroTik**:
  - Profil paket PPPoE, IP Pool, NAS/Router MikroTik, dan data pelanggan PPPoE.
  - Import pelanggan dari file export MikroTik (`.rsc`).
  - Disconnect/kick sesi aktif via RADIUS CoA (UDP `3799`) dengan fallback RouterOS API.
- **Hotspot Voucher**:
  - Manajemen profil hotspot, generate voucher per batch, statistik voucher, cetak struk thermal, dan kick sesi aktif.
- **Billing, PPN & Auto-Isolir**:
  - Generate invoice bulanan otomatis berdasarkan tanggal jatuh tempo pelanggan dan cek overdue/auto-isolir berkala (tiap 1 jam).
  - Pengaturan **Enable PPN** & **Tarif PPN (%)** per tenant yang otomatis dihitung pada invoice baru (otomatis maupun manual).
  - Cetak / ekspor PDF **Invoice standar A4** menggunakan brand, logo, kontak, NPWP tenant, serta rincian subtotal & PPN.
- **Payment Gateway & Portal Pelanggan**:
  - Integrasi **Tripay**, **Midtrans**, **Xendit**, dan **Duitku** lengkap dengan webhook dan halaman landing isolir (`/isolated`).
  - Portal pelanggan (`customer-web`) untuk melihat status koneksi, riwayat tagihan, pembayaran online, dan cetak invoice A4.
- **Integrasi WhatsApp**:
  - Pengiriman notifikasi tagihan/invoice via WhatsApp beserta panel status di halaman tagihan.

---

## Menjalankan dengan Docker Compose

```bash
cp .env.example .env
# Sesuaikan konfigurasi environment di .env bila perlu

docker compose up -d --build
```

Akses aplikasi:
- **Portal Admin**: `http://localhost:8080`
- **Portal Pelanggan**: `http://localhost:8082`
- **Backend API**: `http://localhost:8081`
- **RADIUS Auth / Acct**: UDP `1812` / `1813`

---

## Pengembangan Lokal

### Frontend
```bash
npm install
npm run dev      # Development server
npm run build    # Production build ke dist/
```

### Backend API
```bash
cd backend
go build ./...
go test ./...
```

### GoRADIUS Server
```bash
cd goradius
go build ./...
```
