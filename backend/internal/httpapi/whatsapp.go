package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"radius/backend/internal/auth"
	"radius/backend/internal/whatsapp"
)

// WhatsAppHandler exposes per-tenant WhatsApp (GoWA) management. Svc is nil
// when WA_GOWA_URL is not set; every mutating endpoint then answers 503.
type WhatsAppHandler struct {
	Pool *pgxpool.Pool
	Svc  *whatsapp.Service
}

func (h *WhatsAppHandler) tenantID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	if !canAccessTenant(r, id) {
		writeError(w, http.StatusForbidden, "cannot access other tenant")
		return 0, false
	}
	return id, true
}

func (h *WhatsAppHandler) requireSvc(w http.ResponseWriter) bool {
	if h.Svc == nil {
		writeError(w, http.StatusServiceUnavailable, "integrasi WhatsApp belum dikonfigurasi di server (WA_GOWA_URL)")
		return false
	}
	return true
}

// State returns connection status, queue counters and the (read-only) limits.
func (h *WhatsAppHandler) State(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok {
		return
	}
	if h.Svc == nil {
		writeJSON(w, http.StatusOK, whatsapp.TenantState{Configured: false, Status: whatsapp.StatusDisconnected})
		return
	}
	st, err := h.Svc.State(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// Refresh re-reads the live status from GoWA (used while the QR is shown).
func (h *WhatsAppHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok || !h.requireSvc(w) {
		return
	}
	deviceID, err := h.Svc.EnsureTenant(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := h.Svc.RefreshStatus(r.Context(), id, deviceID); err != nil {
		writeError(w, http.StatusBadGateway, "gagal menghubungi layanan WhatsApp: "+err.Error())
		return
	}
	h.State(w, r)
}

// Login creates the device slot if needed and returns a fresh QR as a data URL.
func (h *WhatsAppHandler) Login(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok || !h.requireSvc(w) {
		return
	}
	ctx := r.Context()
	deviceID, err := h.Svc.EnsureTenant(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.Svc.Client.EnsureDevice(ctx, deviceID); err != nil {
		writeError(w, http.StatusBadGateway, "gagal menyiapkan device WhatsApp: "+err.Error())
		return
	}
	if st, err := h.Svc.RefreshStatus(ctx, id, deviceID); err == nil && st == whatsapp.StatusConnected {
		writeJSON(w, http.StatusOK, map[string]interface{}{"connected": true})
		return
	}
	qr, dur, err := h.Svc.Client.LoginQR(ctx, deviceID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil QR login: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"connected": false, "qr": qr, "durationSec": dur})
}

func (h *WhatsAppHandler) Logout(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok || !h.requireSvc(w) {
		return
	}
	deviceID, err := h.Svc.EnsureTenant(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.Svc.Client.Logout(r.Context(), deviceID); err != nil && !errors.Is(err, whatsapp.ErrDeviceNotFound) {
		writeError(w, http.StatusBadGateway, "gagal logout WhatsApp: "+err.Error())
		return
	}
	_, _ = h.Pool.Exec(r.Context(), `UPDATE tenant_whatsapp SET status='disconnected', phone=NULL, updated_at=now() WHERE tenant_id=$1`, id)
	h.State(w, r)
}

// UpdateSettings toggles automatic invoice sending (tenant admins) and the
// send-hours window (superadmin only). Both fields are optional. The numeric
// rate limits stay platform-wide env settings.
func (h *WhatsAppHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok || !h.requireSvc(w) {
		return
	}
	var req struct {
		Enabled    *bool `json:"enabled"`
		SendWindow *bool `json:"sendWindow"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.SendWindow != nil {
		if claims, ok := auth.ClaimsFromContext(r.Context()); !ok || claims.Role != "superadmin" {
			writeError(w, http.StatusForbidden, "hanya superadmin yang bisa mengubah jam kirim")
			return
		}
	}
	if _, err := h.Svc.EnsureTenant(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE tenant_whatsapp
		SET enabled = COALESCE($2, enabled), send_window_enabled = COALESCE($3, send_window_enabled), updated_at = now()
		WHERE tenant_id=$1`, id, req.Enabled, req.SendWindow); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Enabled != nil && *req.Enabled {
		_, _ = h.Svc.EnqueueDueInvoices(r.Context())
	}
	h.State(w, r)
}

func (h *WhatsAppHandler) Outbox(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tenantID(w, r)
	if !ok {
		return
	}
	if h.Svc == nil {
		writeJSON(w, http.StatusOK, []whatsapp.OutboxItem{})
		return
	}
	items, err := h.Svc.Outbox(r.Context(), id, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// SendInvoice queues one invoice ("Kirim WA" button). It still goes through
// the per-number rate limit, ahead of automatic reminders.
func (h *WhatsAppHandler) SendInvoice(w http.ResponseWriter, r *http.Request) {
	if !h.requireSvc(w) {
		return
	}
	invoiceID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	var tenantID int64
	var status string
	var phone *string
	q := `SELECT i.tenant_id, i.status, u.phone_number FROM invoices i JOIN pppoe_users u ON u.id = i.user_id WHERE i.id = $1`
	args := []interface{}{invoiceID}
	if scope != nil {
		q += " AND i.tenant_id = $2"
		args = append(args, *scope)
	}
	if err := h.Pool.QueryRow(r.Context(), q, args...).Scan(&tenantID, &status, &phone); err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}
	if status != "UNPAID" && status != "OVERDUE" {
		writeError(w, http.StatusBadRequest, "hanya invoice UNPAID/OVERDUE yang bisa dikirim")
		return
	}
	if phone == nil {
		writeError(w, http.StatusBadRequest, "pelanggan belum punya nomor HP")
		return
	}
	if _, err := whatsapp.NormalizePhone(*phone); err != nil {
		writeError(w, http.StatusBadRequest, "nomor HP pelanggan tidak valid: "+err.Error())
		return
	}

	st, err := h.Svc.State(r.Context(), tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if st.Status != whatsapp.StatusConnected {
		writeError(w, http.StatusBadRequest, "WhatsApp tenant belum terhubung. Hubungkan dulu di halaman Profil Tenant.")
		return
	}

	var createdBy *int64
	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		createdBy = &claims.UserID
	}
	outboxID, err := h.Svc.EnqueueManual(r.Context(), tenantID, invoiceID, createdBy)
	if errors.Is(err, whatsapp.ErrAlreadyQueued) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]interface{}{
		"outboxId":     outboxID,
		"pendingCount": st.PendingCount + 1,
		"message":      "Invoice masuk antrean WhatsApp",
	})
}

// Webhook receives GoWA events. Only device-level events matter here.
func (h *WhatsAppHandler) Webhook(secret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Svc == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad body")
			return
		}
		if !whatsapp.VerifySignature(secret, body, r.Header.Get("X-Hub-Signature-256")) {
			writeError(w, http.StatusUnauthorized, "invalid signature")
			return
		}
		var ev whatsapp.WebhookEvent
		if err := json.Unmarshal(body, &ev); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		switch ev.Event {
		case "device.logged_out":
			err = h.Svc.MarkLoggedOut(r.Context(), ev.SessionID, ev.Payload.Reason)
		case "device.temporary_ban":
			err = h.Svc.MarkTemporaryBan(r.Context(), ev.SessionID)
		}
		if err != nil {
			log.Printf("[whatsapp] webhook %s %s: %v", ev.Event, ev.SessionID, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
