package auth

import "github.com/golang-jwt/jwt/v5"

// Claims identifies the logged-in admin_users row a request is acting as.
// TenantID is nil only for the superadmin role, which spans all tenants.
type Claims struct {
	UserID   int64  `json:"uid"`
	TenantID *int64 `json:"tenant_id"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}
