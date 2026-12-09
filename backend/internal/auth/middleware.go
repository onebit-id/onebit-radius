package auth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

var errNoClaims = errors.New("no claims in request context")

type contextKey string

const claimsContextKey contextKey = "claims"

// RequireAuth parses the Authorization: Bearer <token> header, rejects the
// request with 401 if it's missing/invalid/expired, and otherwise injects
// the parsed claims into the request context for downstream handlers.
func RequireAuth(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			raw, ok := strings.CutPrefix(header, "Bearer ")
			if !ok || raw == "" {
				http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
				return
			}
			claims, err := ParseToken(secret, raw)
			if err != nil {
				http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), claimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole rejects the request with 403 unless the authenticated user's
// role is one of the given roles. Must run after RequireAuth.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok || !allowed[claims.Role] {
				http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*Claims)
	return claims, ok
}

// ResolveTenantScope returns the tenant_id a request's queries should be
// filtered by. Non-superadmin roles are always scoped to their own tenant,
// regardless of any client-supplied query param, to prevent a Tenant Admin
// from reading/writing another tenant's data by guessing an id. Superadmin
// sees every tenant (nil) unless it explicitly asks to filter via
// ?tenant_id= or X-Tenant-Id header.
func ResolveTenantScope(r *http.Request) (*int64, error) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		return nil, errNoClaims
	}
	if claims.Role != "superadmin" {
		return claims.TenantID, nil
	}
	q := r.URL.Query().Get("tenant_id")
	if q == "" {
		q = r.Header.Get("X-Tenant-Id")
	}
	if q == "" || q == "0" || q == "all" {
		return nil, nil
	}
	id, err := strconv.ParseInt(q, 10, 64)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// ResolveTenantForCreate returns the tenant_id a new row should be created
// under. Non-superadmin roles are always pinned to their own tenant
// (client-supplied tenant ids are ignored, to prevent creating rows under a
// tenant the caller doesn't belong to). Superadmin must supply requested or
// have an active X-Tenant-Id header.
func ResolveTenantForCreate(r *http.Request, requested *int64) (*int64, error) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		return nil, errNoClaims
	}
	if claims.Role != "superadmin" {
		return claims.TenantID, nil
	}
	if requested != nil && *requested > 0 {
		return requested, nil
	}
	if h := r.Header.Get("X-Tenant-Id"); h != "" && h != "0" && h != "all" {
		if id, err := strconv.ParseInt(h, 10, 64); err == nil && id > 0 {
			return &id, nil
		}
	}
	return nil, errors.New("tenantId is required")
}
