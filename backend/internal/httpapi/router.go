package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/genieacs"
	"radius/backend/internal/secret"
	"radius/backend/internal/store"
	"radius/backend/internal/tunnel"
	"radius/backend/internal/whatsapp"
)

// writableRoles may create/update/delete NAS, PPPoE profiles/users, and IP
// pools. Viewer is intentionally excluded - read-only.
var writableRoles = []string{"superadmin", "tenant_admin", "operator"}

// allRoles may read (GET) every tenant-scoped resource.
var allRoles = []string{"superadmin", "tenant_admin", "operator", "viewer"}

// waSvc may be nil when the WhatsApp integration is not configured.
func NewRouter(pool *pgxpool.Pool, jwtSecret []byte, waSvc *whatsapp.Service, waWebhookSecret string, box *secret.Box, genieURL string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	authHandler := &AuthHandler{Pool: pool, JWTSecret: jwtSecret}
	r.Post("/api/auth/login", authHandler.Login)
	r.Get("/api/public/auth-config", authHandler.PublicConfig)
	r.Get("/api/public/branding", (&IspSettingsHandler{Pool: pool}).PublicBranding)

	customerHandler := &CustomerHandler{Pool: pool, JWTSecret: jwtSecret}
	r.Post("/api/customer/auth/login", customerHandler.Login)

	invoices := &InvoiceHandler{Pool: pool}
	pgHandler := &PaymentGatewayHandler{Pool: pool}

	// Public endpoints
	r.Get("/api/public/isolated-info", invoices.PublicIsolatedInfo)
	r.Get("/api/public/invoices/{id}/payment-channels", pgHandler.GetPublicPaymentChannels)
	r.Post("/api/public/invoices/{id}/pay-pg", pgHandler.CreatePublicPayment)
	r.Get("/api/public/invoices/{id}/status", pgHandler.CheckStatus)
	r.Post("/api/public/webhook/{provider}", pgHandler.HandleWebhook)

	wa := &WhatsAppHandler{Pool: pool, Svc: waSvc}
	r.Post("/api/public/whatsapp/webhook", wa.Webhook(waWebhookSecret))

	oltStore := store.New(pool)
	oltTermHandler := &OLTTerminalHandler{Store: oltStore, Box: box, JWTSecret: jwtSecret}
	// WebSocket OLT terminal authenticates via ?token= or Bearer header inside OpenTerminal.
	r.Get("/api/olts/{id}/terminal", oltTermHandler.OpenTerminal)

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth(jwtSecret))

		r.Get("/api/auth/me", authHandler.Me)

		// PPPoE Customer Self-Service endpoints
		r.Route("/api/customer", func(r chi.Router) {
			r.With(auth.RequireRole("customer")).Get("/me", customerHandler.Me)
			r.With(auth.RequireRole("customer")).Get("/dashboard", customerHandler.Dashboard)
			r.With(auth.RequireRole("customer")).Get("/invoices", customerHandler.Invoices)
			r.With(auth.RequireRole("customer")).Get("/invoices/{id}", customerHandler.InvoiceDetail)
		})

		r.Route("/api/payment-gateways", func(r chi.Router) {
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Get("/", pgHandler.ListConfigs)
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Put("/{provider}", pgHandler.UpdateConfig)
		})

		tenants := &TenantHandler{Pool: pool}
		r.Route("/api/tenants", func(r chi.Router) {
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Get("/", tenants.List)
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Get("/{id}", tenants.Get)
			r.With(auth.RequireRole("superadmin")).Post("/", tenants.Create)
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Put("/{id}", tenants.Update)
			r.With(auth.RequireRole("superadmin")).Delete("/{id}", tenants.Delete)

			// Kontrak reseller untuk rekap bulanan. % ISP hanya bisa diubah superadmin.
			rekapTenant := &RekapHandler{Pool: pool}
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Get("/{id}/rekap", rekapTenant.GetTenantRekap)
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Put("/{id}/rekap", rekapTenant.UpdateTenantRekap)

			// Per-tenant WhatsApp number (GoWA device). Rate limits are not
			// exposed for editing: they are platform-wide env settings.
			r.Route("/{id}/whatsapp", func(r chi.Router) {
				r.Use(auth.RequireRole("superadmin", "tenant_admin"))
				r.Get("/", wa.State)
				r.Post("/refresh", wa.Refresh)
				r.Post("/login", wa.Login)
				r.Post("/logout", wa.Logout)
				r.Put("/settings", wa.UpdateSettings)
				r.Get("/outbox", wa.Outbox)
			})
		})

		adminUsers := &AdminUserHandler{Pool: pool}
		r.With(auth.RequireRole("superadmin", "tenant_admin")).Route("/api/admin-users", func(r chi.Router) {
			r.Get("/", adminUsers.List)
			r.Post("/", adminUsers.Create)
			r.Put("/{id}", adminUsers.Update)
			r.Delete("/{id}", adminUsers.Delete)
		})

		profiles := &PppoeProfileHandler{Pool: pool}
		r.Route("/api/pppoe-profiles", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", profiles.List)
			r.With(auth.RequireRole(writableRoles...)).Post("/", profiles.Create)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", profiles.Update)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", profiles.Delete)
		})

		hotspotProfiles := &HotspotProfileHandler{Pool: pool}
		r.Route("/api/hotspot-profiles", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", hotspotProfiles.List)
			r.With(auth.RequireRole(writableRoles...)).Post("/", hotspotProfiles.Create)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", hotspotProfiles.Update)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", hotspotProfiles.Delete)
		})

		hotspotVouchers := &HotspotVoucherHandler{Pool: pool}
		r.Route("/api/hotspot-vouchers", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", hotspotVouchers.List)
			r.With(auth.RequireRole(allRoles...)).Get("/batches", hotspotVouchers.ListBatches)
			r.With(auth.RequireRole(allRoles...)).Get("/stats", hotspotVouchers.Stats)
			r.With(auth.RequireRole(writableRoles...)).Post("/generate", hotspotVouchers.Generate)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", hotspotVouchers.Delete)
			r.With(auth.RequireRole(writableRoles...)).Delete("/batch/{batchId}", hotspotVouchers.DeleteBatch)
			r.With(auth.RequireRole(writableRoles...)).Post("/kick", hotspotVouchers.Kick)
		})

		users := &PppoeUserHandler{Pool: pool}
		netMap := &NetworkMapHandler{Pool: pool}
		r.Route("/api/pppoe-users", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", users.List)
			r.With(auth.RequireRole(writableRoles...)).Post("/", users.Create)
			r.With(auth.RequireRole(writableRoles...)).Post("/import", users.Import)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", users.Update)
			r.With(auth.RequireRole(writableRoles...)).Patch("/{id}/coords", netMap.UpdateCustomerCoords)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", users.Delete)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/kick", users.Kick)
		})

		pools := &IPPoolHandler{Pool: pool}
		r.Route("/api/ip-pools", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", pools.List)
			r.With(auth.RequireRole(writableRoles...)).Post("/", pools.Create)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", pools.Update)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", pools.Delete)
		})

		nasHandler := &NASHandler{Pool: pool}
		r.Route("/api/nas", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", nasHandler.List)
			r.With(auth.RequireRole(writableRoles...)).Post("/", nasHandler.Create)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", nasHandler.Update)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", nasHandler.Delete)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/configure-pppoe", nasHandler.ConfigurePPPoE)
		})

		r.Route("/api/invoices", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", invoices.List)
			r.With(auth.RequireRole(allRoles...)).Get("/{id}", invoices.Get)
			r.With(auth.RequireRole(writableRoles...)).Post("/", invoices.Create)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/pay", invoices.Pay)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/cancel", invoices.Cancel)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/send-wa", wa.SendInvoice)
			r.With(auth.RequireRole(writableRoles...)).Post("/generate-batch", invoices.GenerateBatch)
			r.With(auth.RequireRole(writableRoles...)).Post("/check-overdue", invoices.CheckOverdue)
		})

		r.Route("/api/billing/settings", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", invoices.GetSettings)
			r.With(auth.RequireRole(writableRoles...)).Put("/", invoices.UpdateSettings)
			r.With(auth.RequireRole(writableRoles...)).Post("/sync-isolir-rules", invoices.SyncIsolirRules)
		})

		rekap := &RekapHandler{Pool: pool}
		r.Route("/api/reports/rekap-bulanan", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/settings", rekap.GetSettings)
			r.With(auth.RequireRole(allRoles...)).Post("/export", rekap.Export)
			r.With(auth.RequireRole("superadmin")).Post("/export-all", rekap.ExportAll)
		})

		ispSettings := &IspSettingsHandler{Pool: pool}
		r.Route("/api/isp-settings", func(r chi.Router) {
			r.With(auth.RequireRole("superadmin", "tenant_admin")).Get("/", ispSettings.Get)
			r.With(auth.RequireRole("superadmin")).Put("/", ispSettings.Update)
		})

		radacct := &RadAcctHandler{Pool: pool}
		r.Route("/api/radacct", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", radacct.List)
			r.With(auth.RequireRole(allRoles...)).Get("/stats", radacct.Stats)
			r.With(auth.RequireRole(writableRoles...)).Post("/kick", radacct.Kick)
		})

		dashboard := &DashboardHandler{Pool: pool}
		r.With(auth.RequireRole(allRoles...)).Get("/api/dashboard/stats", dashboard.GetStats)

		// ---- Tunnel Module (CHR + VPN + Port Forwarding) ----
		tunnelSvc := tunnel.NewService(tunnel.NewStore(pool), box)
		tunnelH := &TunnelHandler{Pool: pool, Svc: tunnelSvc}
		r.Route("/api/tunnel", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/servers", tunnelH.ListServers)
			r.With(auth.RequireRole("superadmin")).Post("/servers", tunnelH.CreateServer)
			r.With(auth.RequireRole("superadmin")).Put("/servers/{id}", tunnelH.UpdateServer)
			r.With(auth.RequireRole("superadmin")).Delete("/servers/{id}", tunnelH.DeleteServer)
			r.With(auth.RequireRole("superadmin")).Get("/servers/{id}/status", tunnelH.ServerStatus)

			r.With(auth.RequireRole(allRoles...)).Get("/accounts", tunnelH.ListAccounts)
			r.With(auth.RequireRole(allRoles...)).Get("/accounts/live", tunnelH.LiveAccounts)
			r.With(auth.RequireRole(writableRoles...)).Post("/accounts", tunnelH.CreateAccount)
			r.With(auth.RequireRole(allRoles...)).Get("/accounts/{id}/connect", tunnelH.ConnectAccount)
			r.With(auth.RequireRole(writableRoles...)).Post("/accounts/{id}/toggle", tunnelH.ToggleAccount)
			r.With(auth.RequireRole(writableRoles...)).Post("/accounts/{id}/disconnect", tunnelH.DisconnectAccount)
			r.With(auth.RequireRole(writableRoles...)).Post("/accounts/{id}/reset-password", tunnelH.ResetAccountPassword)
			r.With(auth.RequireRole(writableRoles...)).Post("/accounts/{id}/register-nas", tunnelH.RegisterAsNAS)
			r.With(auth.RequireRole(writableRoles...)).Delete("/accounts/{id}", tunnelH.DeleteAccount)

			r.With(auth.RequireRole(allRoles...)).Get("/forwards", tunnelH.ListForwards)
			r.With(auth.RequireRole(writableRoles...)).Post("/forwards", tunnelH.CreateForward)
			r.With(auth.RequireRole(writableRoles...)).Post("/forwards/{id}/toggle", tunnelH.ToggleForward)
			r.With(auth.RequireRole(writableRoles...)).Delete("/forwards/{id}", tunnelH.DeleteForward)
		})

		// ---- OLT & FTTx Management ----
		oltH := &OLTHandler{Store: oltStore, Box: box}
		r.Route("/api/olts", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", oltH.ListOLTs)
			r.With(auth.RequireRole(writableRoles...)).Post("/", oltH.CreateOLT)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", oltH.UpdateOLT)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", oltH.DeleteOLT)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/poll", oltH.PollNow)
			r.With(auth.RequireRole(allRoles...)).Get("/{id}/profiles", oltH.ListProfiles)
			r.With(auth.RequireRole(writableRoles...)).Post("/{id}/profiles/sync", oltH.SyncProfiles)
			r.With(auth.RequireRole(allRoles...)).Get("/{id}/snmp/interfaces", oltH.ListSNMPInterfaces)
			r.With(auth.RequireRole(allRoles...)).Get("/{id}/transceiver-history", oltH.ONUTransceiverHistory)
			r.With(auth.RequireRole(writableRoles...)).Get("/{id}/terminal/logs", oltTermHandler.TerminalLogs)
		})
		r.With(auth.RequireRole(allRoles...)).Get("/api/onus", oltH.ListONUs)
		r.With(auth.RequireRole(allRoles...)).Get("/api/illegal-onus", oltH.ListIllegalONUs)
		r.With(auth.RequireRole(allRoles...)).Get("/api/activations", oltH.ListActivations)
		r.With(auth.RequireRole(writableRoles...)).Post("/api/olts/{id}/activate", oltH.QueueActivation)
		r.With(auth.RequireRole(allRoles...)).Get("/api/snmp", oltH.ListSNMP)

		r.Route("/api/cleanup", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/candidates", oltH.ListCleanupCandidates)
			r.With(auth.RequireRole(writableRoles...)).Post("/run", oltH.StartCleanupJob)
			r.With(auth.RequireRole(allRoles...)).Get("/job", oltH.LatestCleanupJob)
			r.With(auth.RequireRole(allRoles...)).Get("/logs", oltH.ListCleanupLogs)
		})

		r.Route("/api/olt-templates", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", oltH.ListTemplates)
			r.With(auth.RequireRole("superadmin")).Post("/", oltH.CreateTemplate)
			r.With(auth.RequireRole("superadmin")).Put("/{id}", oltH.UpdateTemplate)
			r.With(auth.RequireRole("superadmin")).Delete("/{id}", oltH.DeleteTemplate)
		})

		r.Route("/api/hierarchy", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", oltH.GetHierarchy)
			r.With(auth.RequireRole(writableRoles...)).Post("/{level}", oltH.CreateHierarchyNode)
			r.With(auth.RequireRole(writableRoles...)).Put("/{level}/{id}/coords", oltH.UpdateHierarchyNodeCoords)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{level}/{id}", oltH.DeleteHierarchyNode)
		})

		// ---- Network Map & ODP ----
		r.With(auth.RequireRole(allRoles...)).Get("/api/network-map", netMap.GetMapData)
		r.Route("/api/odps", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/", netMap.ListODPs)
			r.With(auth.RequireRole(writableRoles...)).Post("/", netMap.CreateODP)
			r.With(auth.RequireRole(writableRoles...)).Put("/{id}", netMap.UpdateODP)
			r.With(auth.RequireRole(writableRoles...)).Patch("/{id}/coords", netMap.UpdateODPCoords)
			r.With(auth.RequireRole(writableRoles...)).Delete("/{id}", netMap.DeleteODP)
		})

		// ---- ACS (GenieACS TR-069) ----
		acsH := &ACSHandler{Pool: pool, Client: genieacs.New(genieURL)}
		r.Route("/api/acs", func(r chi.Router) {
			r.With(auth.RequireRole(allRoles...)).Get("/status", acsH.Status)
			r.With(auth.RequireRole("superadmin")).Post("/setup-defaults", acsH.SetupDefaults)
			r.With(auth.RequireRole(allRoles...)).Get("/devices", acsH.ListDevices)
			r.With(auth.RequireRole(writableRoles...)).Post("/devices/claim", acsH.ClaimDevice)
			r.With(auth.RequireRole(allRoles...)).Get("/devices/{id}", acsH.GetDevice)
			r.With(auth.RequireRole(writableRoles...)).Post("/devices/{id}/action", acsH.PushDeviceAction)
			r.With(auth.RequireRole(writableRoles...)).Post("/devices/{id}/tags", acsH.AddTag)
			r.With(auth.RequireRole(writableRoles...)).Delete("/devices/{id}/tags/{tag}", acsH.RemoveTag)
			r.With(auth.RequireRole(writableRoles...)).Delete("/devices/{id}", acsH.DeleteDevice)
			r.With(auth.RequireRole(allRoles...)).Get("/faults", acsH.ListFaults)
			r.With(auth.RequireRole(writableRoles...)).Delete("/faults/{id}", acsH.DeleteFault)
			r.With(auth.RequireRole("superadmin")).Get("/config", acsH.ListConfig)
		})
	})

	return r
}
