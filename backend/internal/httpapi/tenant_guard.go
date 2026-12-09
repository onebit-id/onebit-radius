package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// rowTenant returns the tenant_id of the row with the given id in table, as
// long as that row is visible to scope (nil scope = superadmin, sees all).
// table must be a constant from the caller, never user input.
func rowTenant(ctx context.Context, pool *pgxpool.Pool, table string, id int64, scope *int64) (int64, error) {
	var tenantID int64
	err := pool.QueryRow(ctx,
		"SELECT tenant_id FROM "+table+" WHERE id=$1 AND ($2::bigint IS NULL OR tenant_id=$2)",
		id, scope).Scan(&tenantID)
	return tenantID, err
}

// nasInTenant reports whether the NAS belongs to the tenant. Handlers must
// check this before using a client-supplied nasId to reach a router.
func nasInTenant(ctx context.Context, pool *pgxpool.Pool, nasID, tenantID int64) bool {
	var ok bool
	err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM nas WHERE id=$1 AND tenant_id=$2)", nasID, tenantID).Scan(&ok)
	return err == nil && ok
}
