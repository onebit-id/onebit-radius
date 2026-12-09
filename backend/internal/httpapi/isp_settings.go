package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// IspSettings is the identity of the ISP that owns this installation. Every
// tenant is one of its resellers, so these values are global (one row) and
// only the superadmin may change them.
type IspSettings struct {
	IspName         string  `json:"ispName"`
	RecapTitle      string  `json:"recapTitle"`
	Place           string  `json:"place"`
	BhpUsoRate      float64 `json:"bhpUsoRate"`      // percent, e.g. 1.75
	DefaultIspShare float64 `json:"defaultIspShare"` // percent for resellers without their own share
	SignerName      string  `json:"signerName"`
	SignerTitle     string  `json:"signerTitle"`
	// Application logo (data URL). Empty = built-in Onebit logo. LogoDark is
	// the variant for dark mode; falls back to Logo when empty. Not loaded by
	// loadIspSettings (the recap doesn't need them).
	Logo     string `json:"logo"`
	LogoDark string `json:"logoDark"`
}

// IspBranding is the public (unauthenticated) part shown on login pages.
type IspBranding struct {
	IspName  string `json:"ispName"`
	Logo     string `json:"logo"`
	LogoDark string `json:"logoDark"`
}

func loadIspBranding(ctx context.Context, pool *pgxpool.Pool) (IspBranding, error) {
	var b IspBranding
	err := pool.QueryRow(ctx, `SELECT isp_name, logo, logo_dark FROM isp_settings WHERE id = 1`).Scan(&b.IspName, &b.Logo, &b.LogoDark)
	return b, err
}

type IspSettingsHandler struct {
	Pool *pgxpool.Pool
}

func loadIspSettings(ctx context.Context, pool *pgxpool.Pool) (IspSettings, error) {
	var s IspSettings
	err := pool.QueryRow(ctx, `
		SELECT isp_name, recap_title, place, bhp_uso_rate::float8, default_isp_share::float8, signer_name, signer_title
		FROM isp_settings WHERE id = 1`,
	).Scan(&s.IspName, &s.RecapTitle, &s.Place, &s.BhpUsoRate, &s.DefaultIspShare, &s.SignerName, &s.SignerTitle)
	return s, err
}

func validPercent(v float64) bool { return v >= 0 && v <= 100 }

func (h *IspSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	s, err := loadIspSettings(r.Context(), h.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	b, err := loadIspBranding(r.Context(), h.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Logo, s.LogoDark = b.Logo, b.LogoDark
	writeJSON(w, http.StatusOK, s)
}

// PublicBranding serves the ISP name and logos to every page, including the
// admin and customer login screens, so it needs no authentication.
func (h *IspSettingsHandler) PublicBranding(w http.ResponseWriter, r *http.Request) {
	b, err := loadIspBranding(r.Context(), h.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, b)
}

func (h *IspSettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	var s IspSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&s); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if !validPercent(s.BhpUsoRate) || !validPercent(s.DefaultIspShare) {
		writeError(w, http.StatusBadRequest, "persentase harus antara 0 sampai 100")
		return
	}
	for _, logo := range []*string{&s.Logo, &s.LogoDark} {
		if err := validateLogo(logo); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	_, err := h.Pool.Exec(r.Context(), `
		UPDATE isp_settings SET isp_name=$1, recap_title=$2, place=$3, bhp_uso_rate=$4, default_isp_share=$5,
		       signer_name=$6, signer_title=$7, logo=$8, logo_dark=$9, updated_at=now()
		WHERE id = 1`,
		strings.TrimSpace(s.IspName), strings.TrimSpace(s.RecapTitle), strings.TrimSpace(s.Place),
		s.BhpUsoRate, s.DefaultIspShare, strings.TrimSpace(s.SignerName), strings.TrimSpace(s.SignerTitle),
		s.Logo, s.LogoDark)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.Get(w, r)
}
