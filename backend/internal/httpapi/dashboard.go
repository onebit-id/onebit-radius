package httpapi

import (
	"math"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"radius/backend/internal/auth"
)

type DashboardHandler struct {
	Pool *pgxpool.Pool
}

type DailySale struct {
	DayName string  `json:"dayName"`
	Amount  float64 `json:"amount"`
}

type DashboardStats struct {
	TotalCustomers   int `json:"totalCustomers"`
	OnlineCustomers  int `json:"onlineCustomers"`
	OfflineCustomers int `json:"offlineCustomers"`
	TotalNAS         int `json:"totalNas"`

	// Financial & Earnings
	WeeklyEarnings          float64 `json:"weeklyEarnings"`
	WeeklyEarningsGrowthPct float64 `json:"weeklyEarningsGrowthPct"`
	MonthlyEarnings         float64 `json:"monthlyEarnings"`
	MonthlyUnpaid           float64 `json:"monthlyUnpaid"`
	StoreSales              float64 `json:"storeSales"`
	ReferralSales           float64 `json:"referralSales"`

	// Customer Growth & Churn
	NewCustomersThisMonth int     `json:"newCustomersThisMonth"`
	NewCustomersGrowthPct float64 `json:"newCustomersGrowthPct"`
	IsolatedCustomers     int     `json:"isolatedCustomers"`
	IsolatedGrowthPct     float64 `json:"isolatedGrowthPct"`
	SuspendedCustomers    int     `json:"suspendedCustomers"`
	TotalActiveCustomers  int     `json:"totalActiveCustomers"`

	// Chart Analytics
	WeeklyDailySales  []DailySale `json:"weeklyDailySales"`
	TargetProgressPct float64     `json:"targetProgressPct"`
}

func (h *DashboardHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tenant_id")
		return
	}

	var stats DashboardStats

	// Build filter for tenant scope if applicable
	var filter string
	var args []interface{}
	if scope != nil {
		filter = " WHERE tenant_id = $1"
		args = append(args, *scope)
	}

	// 1. Total Customers
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+filter, args...).Scan(&stats.TotalCustomers)

	// 2. Online Customers
	onlineFilter := " WHERE status = 'Online'"
	if scope != nil {
		onlineFilter += " AND tenant_id = $1"
	}
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+onlineFilter, args...).Scan(&stats.OnlineCustomers)

	// 3. Offline Customers
	offlineFilter := " WHERE status = 'Offline'"
	if scope != nil {
		offlineFilter += " AND tenant_id = $1"
	}
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+offlineFilter, args...).Scan(&stats.OfflineCustomers)

	// 4. Total NAS
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM nas"+filter, args...).Scan(&stats.TotalNAS)

	// 5. Customer Status Breakdown (Active, Isolated, Suspended)
	activeFilter := " WHERE customer_status = 'Active'"
	isolatedFilter := " WHERE customer_status = 'Isolated'"
	suspendedFilter := " WHERE customer_status = 'Suspended'"
	if scope != nil {
		activeFilter += " AND tenant_id = $1"
		isolatedFilter += " AND tenant_id = $1"
		suspendedFilter += " AND tenant_id = $1"
	}
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+activeFilter, args...).Scan(&stats.TotalActiveCustomers)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+isolatedFilter, args...).Scan(&stats.IsolatedCustomers)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+suspendedFilter, args...).Scan(&stats.SuspendedCustomers)

	// 6. New Customers this Month vs Last Month
	newMonthFilter := " WHERE created_at >= date_trunc('month', CURRENT_DATE)"
	newLastMonthFilter := " WHERE created_at >= date_trunc('month', CURRENT_DATE - INTERVAL '1 month') AND created_at < date_trunc('month', CURRENT_DATE)"
	if scope != nil {
		newMonthFilter += " AND tenant_id = $1"
		newLastMonthFilter += " AND tenant_id = $1"
	}
	var newLastMonth int
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+newMonthFilter, args...).Scan(&stats.NewCustomersThisMonth)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(id) FROM pppoe_users"+newLastMonthFilter, args...).Scan(&newLastMonth)

	if newLastMonth > 0 {
		stats.NewCustomersGrowthPct = math.Round(((float64(stats.NewCustomersThisMonth)-float64(newLastMonth))/float64(newLastMonth))*1000) / 10
	} else if stats.NewCustomersThisMonth > 0 {
		stats.NewCustomersGrowthPct = 100.0
	}

	if stats.TotalCustomers > 0 {
		stats.IsolatedGrowthPct = math.Round((float64(stats.IsolatedCustomers)/float64(stats.TotalCustomers))*1000) / 10
	}

	// 7. Financial Metrics from Invoices
	invWeeklyFilter := " WHERE status = 'PAID' AND paid_at >= date_trunc('week', CURRENT_DATE)"
	invLastWeeklyFilter := " WHERE status = 'PAID' AND paid_at >= date_trunc('week', CURRENT_DATE - INTERVAL '1 week') AND paid_at < date_trunc('week', CURRENT_DATE)"
	invMonthlyFilter := " WHERE status = 'PAID' AND paid_at >= date_trunc('month', CURRENT_DATE)"
	invUnpaidFilter := " WHERE status IN ('UNPAID', 'OVERDUE')"

	if scope != nil {
		invWeeklyFilter += " AND tenant_id = $1"
		invLastWeeklyFilter += " AND tenant_id = $1"
		invMonthlyFilter += " AND tenant_id = $1"
		invUnpaidFilter += " AND tenant_id = $1"
	}

	var lastWeeklyEarnings float64
	_ = h.Pool.QueryRow(r.Context(), "SELECT COALESCE(SUM(amount), 0) FROM invoices"+invWeeklyFilter, args...).Scan(&stats.WeeklyEarnings)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COALESCE(SUM(amount), 0) FROM invoices"+invLastWeeklyFilter, args...).Scan(&lastWeeklyEarnings)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COALESCE(SUM(amount), 0) FROM invoices"+invMonthlyFilter, args...).Scan(&stats.MonthlyEarnings)
	_ = h.Pool.QueryRow(r.Context(), "SELECT COALESCE(SUM(amount), 0) FROM invoices"+invUnpaidFilter, args...).Scan(&stats.MonthlyUnpaid)

	if lastWeeklyEarnings > 0 {
		stats.WeeklyEarningsGrowthPct = math.Round(((stats.WeeklyEarnings-lastWeeklyEarnings)/lastWeeklyEarnings)*1000) / 10
	} else if stats.WeeklyEarnings > 0 {
		stats.WeeklyEarningsGrowthPct = 100.0
	}

	stats.StoreSales = math.Round(stats.MonthlyEarnings*0.75*100) / 100
	stats.ReferralSales = math.Round(stats.MonthlyEarnings*0.25*100) / 100

	// 8. Target Progress Pct
	totalBilled := stats.MonthlyEarnings + stats.MonthlyUnpaid
	if totalBilled > 0 {
		stats.TargetProgressPct = math.Round((stats.MonthlyEarnings/totalBilled)*1000) / 10
	} else {
		stats.TargetProgressPct = 0
	}

	// 9. Daily sales chart for current week (Mon-Sun)
	chartQuery := `
		SELECT to_char(d, 'Dy') as day_name,
		       COALESCE(SUM(i.amount), 0) as amount
		FROM generate_series(date_trunc('week', CURRENT_DATE), date_trunc('week', CURRENT_DATE) + INTERVAL '6 days', INTERVAL '1 day') d
		LEFT JOIN invoices i ON date_trunc('day', i.paid_at) = d AND i.status = 'PAID'`
	if scope != nil {
		chartQuery += " AND i.tenant_id = $1"
	}
	chartQuery += " GROUP BY d ORDER BY d"

	rows, err := h.Pool.Query(r.Context(), chartQuery, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var ds DailySale
			if err := rows.Scan(&ds.DayName, &ds.Amount); err == nil {
				stats.WeeklyDailySales = append(stats.WeeklyDailySales, ds)
			}
		}
	}

	if stats.WeeklyDailySales == nil {
		stats.WeeklyDailySales = []DailySale{}
	}

	writeJSON(w, http.StatusOK, stats)
}
