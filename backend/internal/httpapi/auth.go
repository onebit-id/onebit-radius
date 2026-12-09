package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"radius/backend/internal/auth"
)

type AuthHandler struct {
	Pool      *pgxpool.Pool
	JWTSecret []byte
}

type loginRequest struct {
	Username       string `json:"username"`
	Password       string `json:"password"`
	TurnstileToken string `json:"turnstileToken"`
}

type loginUser struct {
	ID                 int64  `json:"id"`
	Username           string `json:"username"`
	Email              string `json:"email"`
	Role               string `json:"role"`
	TenantID           *int64 `json:"tenantId"`
	MustChangePassword bool   `json:"mustChangePassword"`
}

type loginResponse struct {
	Token string    `json:"token"`
	User  loginUser `json:"user"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := verifyTurnstile(r.Context(), req.TurnstileToken, extractClientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var u loginUser
	var passwordHash string
	var tenantStatus *string
	err := h.Pool.QueryRow(r.Context(), `
		SELECT u.id, u.username, u.email, u.password_hash, u.role, u.tenant_id, u.must_change_password, t.status
		FROM admin_users u
		LEFT JOIN tenants t ON t.id = u.tenant_id
		WHERE u.username = $1 AND u.enabled = true
	`, req.Username).Scan(&u.ID, &u.Username, &u.Email, &passwordHash, &u.Role, &u.TenantID, &u.MustChangePassword, &tenantStatus)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if tenantStatus != nil && *tenantStatus != "Active" {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := auth.GenerateToken(h.JWTSecret, u.ID, u.TenantID, u.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Token: token, User: u})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var u loginUser
	err := h.Pool.QueryRow(r.Context(), `
		SELECT id, username, email, role, tenant_id, must_change_password
		FROM admin_users WHERE id = $1
	`, claims.UserID).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.TenantID, &u.MustChangePassword)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// PublicConfig returns public authentication settings (such as the Turnstile site key)
// so the login page can render security widgets without exposing secret keys.
func (h *AuthHandler) PublicConfig(w http.ResponseWriter, r *http.Request) {
	siteKey := strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY"))
	writeJSON(w, http.StatusOK, map[string]string{
		"turnstileSiteKey": siteKey,
	})
}

func verifyTurnstile(ctx context.Context, token, remoteIP string) error {
	secret := strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY"))
	if secret == "" {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return errors.New("verifikasi Cloudflare Turnstile wajib diselesaikan")
	}

	form := url.Values{}
	form.Set("secret", secret)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"https://challenges.cloudflare.com/turnstile/v0/siteverify",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return errors.New("gagal memproses verifikasi Turnstile")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("gagal menghubungi server verifikasi Turnstile")
	}
	defer resp.Body.Close()

	var result struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || !result.Success {
		return errors.New("verifikasi Turnstile gagal atau kedaluwarsa, silakan coba lagi")
	}
	return nil
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
