package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"

	"radius/backend/internal/auth"
)

// RekapHandler builds the monthly reseller recap ("Rekap Bulanan") Excel
// workbook. One installation belongs to one ISP and every tenant is one of its
// resellers: the ISP identity comes from isp_settings, the revenue share is set
// per tenant by the ISP (superadmin), and the reseller identity per tenant.
type RekapHandler struct {
	Pool *pgxpool.Pool
}

// RekapSettings is the effective, server-composed configuration of one
// reseller's recap. It is never taken from the export request body.
type RekapSettings struct {
	Title               string  `json:"title"`
	IspName             string  `json:"ispName"`
	ResellerName        string  `json:"resellerName"`
	RecapPrefix         string  `json:"recapPrefix"`
	Place               string  `json:"place"`
	BhpUsoRate          float64 `json:"bhpUsoRate"` // percent, e.g. 1.75
	IspShare            float64 `json:"ispShare"`   // percent, reseller gets 100 - ispShare
	IspSignerName       string  `json:"ispSignerName"`
	IspSignerTitle      string  `json:"ispSignerTitle"`
	ResellerSignerName  string  `json:"resellerSignerName"`
	ResellerSignerTitle string  `json:"resellerSignerTitle"`
}

// ResellerRekap is what a tenant may edit about itself (tenants.rekap_settings).
type ResellerRekap struct {
	ResellerName        string `json:"resellerName"`
	RecapPrefix         string `json:"recapPrefix"`
	ResellerSignerName  string `json:"resellerSignerName"`
	ResellerSignerTitle string `json:"resellerSignerTitle"`
}

// RekapMonthly are the per-export values that change every month.
type RekapMonthly struct {
	Month           string   `json:"month"` // YYYY-MM
	Basis           string   `json:"basis"` // "period" (default) or "paid"
	OnlyPaid        bool     `json:"onlyPaid"`
	RecapNumber     string   `json:"recapNumber"`
	ReportDate      string   `json:"reportDate"` // YYYY-MM-DD
	Adjustment      float64  `json:"adjustment"`
	PrevCorrection  float64  `json:"prevCorrection"`
	ResellerPayment *float64 `json:"resellerPayment"` // nil = same as total hak reseller
}

type rekapRow struct {
	CustomerID string
	Name       string
	Period     time.Time
	Amount     float64
	Received   float64
	Bandwidth  string
	PaidAt     *time.Time
	Status     string
}

var bulanID = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
var romawi = []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}

// mergeRekapSettings composes the effective settings. raw is the tenant's
// rekap_settings JSON; only reseller-identity fields are read from it, so
// stale keys (e.g. an old ispShare) can never override the ISP's values.
func mergeRekapSettings(isp IspSettings, tenantName string, raw []byte, share *float64) RekapSettings {
	rs := ResellerRekap{ResellerSignerTitle: "RESELLER"}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &rs)
	}
	if strings.TrimSpace(rs.ResellerName) == "" {
		rs.ResellerName = tenantName
	}
	if strings.TrimSpace(rs.ResellerSignerTitle) == "" {
		rs.ResellerSignerTitle = "RESELLER"
	}
	ispShare := isp.DefaultIspShare
	if share != nil {
		ispShare = *share
	}
	title := isp.RecapTitle
	if strings.TrimSpace(title) == "" {
		title = "REKAPITULASI PENDAPATAN DAN PEMBAGIAN HASIL RESELLER"
	}
	return RekapSettings{
		Title:               title,
		IspName:             isp.IspName,
		ResellerName:        rs.ResellerName,
		RecapPrefix:         rs.RecapPrefix,
		Place:               isp.Place,
		BhpUsoRate:          isp.BhpUsoRate,
		IspShare:            ispShare,
		IspSignerName:       isp.SignerName,
		IspSignerTitle:      isp.SignerTitle,
		ResellerSignerName:  rs.ResellerSignerName,
		ResellerSignerTitle: rs.ResellerSignerTitle,
	}
}

type tenantRekapRow struct {
	ID    int64
	Name  string
	Raw   []byte
	Share *float64
}

func (h *RekapHandler) loadTenantRekap(ctx context.Context, tenantID int64) (tenantRekapRow, error) {
	t := tenantRekapRow{ID: tenantID}
	err := h.Pool.QueryRow(ctx,
		`SELECT COALESCE(NULLIF(brand_name, ''), name), rekap_settings, rekap_isp_share::float8 FROM tenants WHERE id = $1`, tenantID,
	).Scan(&t.Name, &t.Raw, &t.Share)
	return t, err
}

func (h *RekapHandler) loadRekapContext(ctx context.Context, tenantID int64) (RekapSettings, error) {
	isp, err := loadIspSettings(ctx, h.Pool)
	if err != nil {
		return RekapSettings{}, err
	}
	t, err := h.loadTenantRekap(ctx, tenantID)
	if err != nil {
		return RekapSettings{}, err
	}
	return mergeRekapSettings(isp, t.Name, t.Raw, t.Share), nil
}

// rekapTenant resolves the single tenant a recap is for. Superadmin must have
// a tenant selected (or use export-all).
func rekapTenant(r *http.Request) (int64, error) {
	scope, err := auth.ResolveTenantScope(r)
	if err != nil {
		return 0, err
	}
	if scope == nil || *scope == 0 {
		return 0, errors.New("pilih tenant terlebih dahulu")
	}
	return *scope, nil
}

func isSuperadmin(r *http.Request) bool {
	c, ok := auth.ClaimsFromContext(r.Context())
	return ok && c.Role == "superadmin"
}

// GetSettings returns the effective (read-only) settings shown in the export
// dialog. Superadmin without a tenant selected gets the ISP values only.
func (h *RekapHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	type resp struct {
		RekapSettings
		TenantSelected bool `json:"tenantSelected"`
		CanExportAll   bool `json:"canExportAll"`
	}
	out := resp{CanExportAll: isSuperadmin(r)}
	tenantID, err := rekapTenant(r)
	if err != nil {
		if !isSuperadmin(r) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		isp, err := loadIspSettings(r.Context(), h.Pool)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out.RekapSettings = mergeRekapSettings(isp, "", nil, nil)
		writeJSON(w, http.StatusOK, out)
		return
	}
	s, err := h.loadRekapContext(r.Context(), tenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "tenant not found")
		return
	}
	out.RekapSettings = s
	out.TenantSelected = true
	writeJSON(w, http.StatusOK, out)
}

// TenantRekapResponse is the "Kontrak Reseller" section of a tenant.
type TenantRekapResponse struct {
	ResellerRekap
	IspShare        float64  `json:"ispShare"`        // effective
	CustomIspShare  *float64 `json:"customIspShare"`  // nil = follows ISP default
	DefaultIspShare float64  `json:"defaultIspShare"` // ISP default
	CanEditShare    bool     `json:"canEditShare"`
}

func (h *RekapHandler) tenantRekapResponse(r *http.Request, tenantID int64) (TenantRekapResponse, error) {
	isp, err := loadIspSettings(r.Context(), h.Pool)
	if err != nil {
		return TenantRekapResponse{}, err
	}
	t, err := h.loadTenantRekap(r.Context(), tenantID)
	if err != nil {
		return TenantRekapResponse{}, err
	}
	s := mergeRekapSettings(isp, t.Name, t.Raw, t.Share)
	return TenantRekapResponse{
		ResellerRekap: ResellerRekap{
			ResellerName: s.ResellerName, RecapPrefix: s.RecapPrefix,
			ResellerSignerName: s.ResellerSignerName, ResellerSignerTitle: s.ResellerSignerTitle,
		},
		IspShare:        s.IspShare,
		CustomIspShare:  t.Share,
		DefaultIspShare: isp.DefaultIspShare,
		CanEditShare:    isSuperadmin(r),
	}, nil
}

func (h *RekapHandler) GetTenantRekap(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !canAccessTenant(r, id) {
		writeError(w, http.StatusForbidden, "cannot access other tenant")
		return
	}
	out, err := h.tenantRekapResponse(r, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "tenant not found")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type updateTenantRekapRequest struct {
	ResellerRekap
	CustomIspShare *float64 `json:"customIspShare"` // superadmin only; null = ISP default
}

// UpdateTenantRekap saves a reseller's recap identity. The revenue share is
// only written when the caller is the superadmin (the ISP); for anyone else
// the field is ignored, so a reseller cannot raise its own share.
func (h *RekapHandler) UpdateTenantRekap(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !canAccessTenant(r, id) {
		writeError(w, http.StatusForbidden, "cannot update other tenant")
		return
	}
	var req updateTenantRekapRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	rs := ResellerRekap{
		ResellerName:        strings.TrimSpace(req.ResellerName),
		RecapPrefix:         strings.TrimSpace(req.RecapPrefix),
		ResellerSignerName:  strings.TrimSpace(req.ResellerSignerName),
		ResellerSignerTitle: strings.TrimSpace(req.ResellerSignerTitle),
	}
	raw, _ := json.Marshal(rs)

	var tagErr error
	var affected int64
	if isSuperadmin(r) {
		if req.CustomIspShare != nil && !validPercent(*req.CustomIspShare) {
			writeError(w, http.StatusBadRequest, "persentase ISP harus antara 0 sampai 100")
			return
		}
		tag, err := h.Pool.Exec(r.Context(),
			`UPDATE tenants SET rekap_settings=$1, rekap_isp_share=$2, updated_at=now() WHERE id=$3`, raw, req.CustomIspShare, id)
		tagErr, affected = err, tag.RowsAffected()
	} else {
		tag, err := h.Pool.Exec(r.Context(),
			`UPDATE tenants SET rekap_settings=$1, updated_at=now() WHERE id=$2`, raw, id)
		tagErr, affected = err, tag.RowsAffected()
	}
	if tagErr != nil {
		writeError(w, http.StatusInternalServerError, tagErr.Error())
		return
	}
	if affected == 0 {
		writeError(w, http.StatusNotFound, "tenant not found")
		return
	}
	h.GetTenantRekap(w, r)
}

func parseMonthly(m RekapMonthly) (month, reportDate time.Time, err error) {
	month, err = time.ParseInLocation("2006-01", m.Month, time.Local)
	if err != nil {
		return month, reportDate, errors.New("month harus berformat YYYY-MM")
	}
	reportDate = time.Now()
	if m.ReportDate != "" {
		if d, err := time.ParseInLocation("2006-01-02", m.ReportDate, time.Local); err == nil {
			reportDate = d
		}
	}
	return month, reportDate, nil
}

func writeXlsx(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_ = f.Write(w)
}

// Export downloads the recap of the tenant in scope.
func (h *RekapHandler) Export(w http.ResponseWriter, r *http.Request) {
	tenantID, err := rekapTenant(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req RekapMonthly
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	month, reportDate, err := parseMonthly(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s, err := h.loadRekapContext(r.Context(), tenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "tenant not found")
		return
	}
	rows, err := h.queryRows(r.Context(), tenantID, month, req.Basis, req.OnlyPaid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	f, err := buildRekapWorkbook(s, req, month, reportDate, rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	writeXlsx(w, f, fmt.Sprintf("REKAP BULANAN %s %s %d.xlsx",
		strings.ToUpper(sanitizeFilename(s.ResellerName)), strings.ToUpper(bulanID[month.Month()]), month.Year()))
}

// ExportAll (superadmin only) downloads one workbook with a summary sheet and
// one recap sheet per active reseller.
func (h *RekapHandler) ExportAll(w http.ResponseWriter, r *http.Request) {
	var req RekapMonthly
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	month, reportDate, err := parseMonthly(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	isp, err := loadIspSettings(r.Context(), h.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	trs, err := h.Pool.Query(r.Context(), `
		SELECT id, COALESCE(NULLIF(brand_name, ''), name), rekap_settings, rekap_isp_share::float8
		FROM tenants WHERE status = 'Active' ORDER BY name`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var tenants []tenantRekapRow
	for trs.Next() {
		var t tenantRekapRow
		if err := trs.Scan(&t.ID, &t.Name, &t.Raw, &t.Share); err != nil {
			trs.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		tenants = append(tenants, t)
	}
	trs.Close()
	if err := trs.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Per-reseller adjustments don't apply to a combined export; they stay
	// editable in the file. The recap number is derived per reseller.
	perTenant := req
	perTenant.RecapNumber = ""
	perTenant.Adjustment, perTenant.PrevCorrection, perTenant.ResellerPayment = 0, 0, nil

	recaps := make([]resellerRecap, 0, len(tenants))
	for _, t := range tenants {
		rows, err := h.queryRows(r.Context(), t.ID, month, req.Basis, req.OnlyPaid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		recaps = append(recaps, resellerRecap{Settings: mergeRekapSettings(isp, t.Name, t.Raw, t.Share), Rows: rows})
	}

	f, err := buildRekapAllWorkbook(isp, perTenant, month, reportDate, recaps)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	writeXlsx(w, f, fmt.Sprintf("REKAP BULANAN SEMUA RESELLER %s %d.xlsx", strings.ToUpper(bulanID[month.Month()]), month.Year()))
}

func sanitizeFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "RESELLER"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '-'
		}
		return r
	}, s)
}

func (h *RekapHandler) queryRows(ctx context.Context, tenantID int64, month time.Time, basis string, onlyPaid bool) ([]rekapRow, error) {
	start := month.Format("2006-01-02")
	end := month.AddDate(0, 1, 0).Format("2006-01-02")

	where := `i.period_start >= $2::date AND i.period_start < $3::date`
	if basis == "paid" {
		// Payments received within the month, whatever period they settle.
		where = `i.status = 'PAID' AND i.paid_at >= $2::date AND i.paid_at < $3::date`
	}
	q := `
		SELECT u.username, COALESCE(NULLIF(u.full_name, ''), u.username), i.period_start, i.amount, i.status,
		       i.paid_at, COALESCE(p.rate_limit, ''), COALESCE(p.name, '')
		FROM invoices i
		JOIN pppoe_users u ON u.id = i.user_id
		LEFT JOIN pppoe_profiles p ON p.id = COALESCE(i.profile_id, u.profile_id)
		WHERE i.tenant_id = $1 AND i.status <> 'CANCELLED' AND ` + where
	if onlyPaid {
		q += ` AND i.status = 'PAID'`
	}
	q += ` ORDER BY u.username, i.period_start`

	rs, err := h.Pool.Query(ctx, q, tenantID, start, end)
	if err != nil {
		return nil, err
	}
	defer rs.Close()

	out := []rekapRow{}
	for rs.Next() {
		var row rekapRow
		var status, rateLimit, profileName string
		if err := rs.Scan(&row.CustomerID, &row.Name, &row.Period, &row.Amount, &status, &row.PaidAt, &rateLimit, &profileName); err != nil {
			return nil, err
		}
		row.Name = strings.ToUpper(row.Name)
		row.Bandwidth = formatBandwidth(rateLimit, profileName)
		switch status {
		case "PAID":
			row.Status = "LUNAS"
			row.Received = row.Amount
		case "OVERDUE":
			row.Status = "JATUH TEMPO"
		default:
			row.Status = "BELUM BAYAR"
		}
		if status != "PAID" {
			row.PaidAt = nil
		}
		out = append(out, row)
	}
	return out, rs.Err()
}

// formatBandwidth turns a MikroTik rate-limit ("10M/20M 30M/40M ...") into
// "20 Mbps" (the larger of rx/tx). Falls back to the profile name.
func formatBandwidth(rateLimit, profileName string) string {
	fields := strings.Fields(rateLimit)
	if len(fields) == 0 {
		return profileName
	}
	best := 0.0
	for _, part := range strings.Split(fields[0], "/") {
		if v := parseRate(part); v > best {
			best = v
		}
	}
	if best <= 0 {
		return profileName
	}
	mbps := best / 1e6
	if mbps < 1 {
		return fmt.Sprintf("%s Kbps", strconv.FormatFloat(best/1e3, 'f', -1, 64))
	}
	return fmt.Sprintf("%s Mbps", strconv.FormatFloat(math.Round(mbps*100)/100, 'f', -1, 64))
}

func parseRate(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	mult := 1.0
	switch s[len(s)-1] {
	case 'k', 'K':
		mult, s = 1e3, s[:len(s)-1]
	case 'm', 'M':
		mult, s = 1e6, s[:len(s)-1]
	case 'g', 'G':
		mult, s = 1e9, s[:len(s)-1]
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v * mult
}

func indoDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), bulanID[t.Month()], t.Year())
}
