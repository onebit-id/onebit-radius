package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"radius/backend/internal/auth"
)

// rscSecret is one PPPoE secret parsed from a MikroTik export (.rsc).
// Only name and password are imported; everything else is ignored.
type rscSecret struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type pppoeImportRequest struct {
	Content   string `json:"content"`
	ProfileID *int64 `json:"profileId"`
	TenantID  *int64 `json:"tenantId"`
	DryRun    bool   `json:"dryRun"`
}

type pppoeImportSkip struct {
	Username string `json:"username"`
	Reason   string `json:"reason"`
}

type pppoeImportResult struct {
	Total    int               `json:"total"`
	Imported int               `json:"imported"`
	Users    []rscSecret       `json:"users"`
	Skipped  []pppoeImportSkip `json:"skipped"`
	DryRun   bool              `json:"dryRun"`
}

// rscLogicalLines joins backslash-continued lines of a RouterOS export.
func rscLogicalLines(content string) []string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	var out []string
	var cur strings.Builder
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if cur.Len() > 0 {
			line = strings.TrimLeft(line, " \t")
		}
		if strings.HasSuffix(line, "\\") && !strings.HasSuffix(line, "\\\\") {
			cur.WriteString(strings.TrimSuffix(line, "\\"))
			continue
		}
		cur.WriteString(line)
		out = append(out, cur.String())
		cur.Reset()
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// rscParseArgs parses `key=value key="quoted value"` pairs, honouring
// RouterOS escapes inside quoted strings.
func rscParseArgs(s string) map[string]string {
	args := map[string]string{}
	i, n := 0, len(s)
	for i < n {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		start := i
		for i < n && s[i] != '=' && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		key := s[start:i]
		if i >= n || s[i] != '=' {
			if key != "" {
				args[key] = ""
			}
			continue
		}
		i++ // skip '='
		var val strings.Builder
		if i < n && s[i] == '"' {
			i++
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					i++
					switch s[i] {
					case 'n':
						val.WriteByte('\n')
					case 't':
						val.WriteByte('\t')
					case '_':
						val.WriteByte(' ')
					default:
						val.WriteByte(s[i])
					}
				} else {
					val.WriteByte(s[i])
				}
				i++
			}
			i++ // closing quote
		} else {
			for i < n && s[i] != ' ' && s[i] != '\t' {
				if s[i] == '\\' && i+1 < n {
					i++
				}
				val.WriteByte(s[i])
				i++
			}
		}
		args[key] = val.String()
	}
	return args
}

// parsePppSecrets extracts `add` entries under `/ppp secret` from an .rsc export.
func parsePppSecrets(content string) ([]rscSecret, []pppoeImportSkip) {
	var secrets []rscSecret
	var skipped []pppoeImportSkip
	section := ""
	for _, line := range rscLogicalLines(content) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "/") {
			// Either a section header ("/ppp secret") or an inline command
			// ("/ppp secret add name=...").
			fields := strings.Fields(line)
			hdr := []string{}
			rest := ""
			for idx, f := range fields {
				if f == "add" || f == "set" || f == "remove" || strings.Contains(f, "=") {
					rest = strings.Join(fields[idx:], " ")
					break
				}
				hdr = append(hdr, f)
			}
			section = strings.ToLower(strings.Join(hdr, " "))
			if rest == "" {
				continue
			}
			line = rest
		}
		if section != "/ppp secret" || !strings.HasPrefix(line, "add ") {
			continue
		}
		args := rscParseArgs(strings.TrimPrefix(line, "add "))
		name := args["name"]
		if name == "" {
			continue
		}
		if svc := args["service"]; svc != "" && svc != "pppoe" && svc != "any" {
			skipped = append(skipped, pppoeImportSkip{Username: name, Reason: "service " + svc + " (bukan pppoe)"})
			continue
		}
		if args["password"] == "" {
			skipped = append(skipped, pppoeImportSkip{Username: name, Reason: "password kosong"})
			continue
		}
		secrets = append(secrets, rscSecret{Username: name, Password: args["password"]})
	}
	return secrets, skipped
}

// Import creates PPPoE users from a MikroTik /ppp secret export (.rsc).
// Only username and password are taken from the file; the profile is chosen
// by the caller. Usernames that already exist for the tenant are skipped.
func (h *PppoeUserHandler) Import(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	var req pppoeImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tenantID, err := auth.ResolveTenantForCreate(r, req.TenantID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ProfileID == nil || *req.ProfileID <= 0 {
		writeError(w, http.StatusBadRequest, "profileId is required")
		return
	}
	var profileOK bool
	if err := h.Pool.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM pppoe_profiles WHERE id=$1 AND tenant_id=$2)`,
		*req.ProfileID, *tenantID).Scan(&profileOK); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !profileOK {
		writeError(w, http.StatusBadRequest, "profile tidak ditemukan untuk tenant ini")
		return
	}

	parsed, skipped := parsePppSecrets(req.Content)
	if len(parsed) == 0 && len(skipped) == 0 {
		writeError(w, http.StatusBadRequest, "tidak ada entri /ppp secret yang ditemukan di file")
		return
	}
	total := len(parsed) + len(skipped)

	// Existing usernames for this tenant, plus duplicates inside the file.
	existing := map[string]bool{}
	rows, err := h.Pool.Query(r.Context(), `SELECT username FROM pppoe_users WHERE tenant_id=$1`, *tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err == nil {
			existing[u] = true
		}
	}
	rows.Close()

	toImport := []rscSecret{}
	seen := map[string]bool{}
	for _, s := range parsed {
		switch {
		case existing[s.Username]:
			skipped = append(skipped, pppoeImportSkip{Username: s.Username, Reason: "sudah ada"})
		case seen[s.Username]:
			skipped = append(skipped, pppoeImportSkip{Username: s.Username, Reason: "duplikat di file"})
		default:
			seen[s.Username] = true
			toImport = append(toImport, s)
		}
	}

	result := pppoeImportResult{
		Total:   total,
		Users:   toImport,
		Skipped: skipped,
		DryRun:  req.DryRun,
	}
	if req.DryRun || len(toImport) == 0 {
		writeJSON(w, http.StatusOK, result)
		return
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	for _, s := range toImport {
		if _, err := tx.Exec(r.Context(),
			`INSERT INTO pppoe_users (username, password, profile_id, status, enabled, tenant_id, customer_status, billing_due_day, auto_isolate, activated_at)
			 VALUES ($1, $2, $3, 'Offline', true, $4, 'Active', 1, true, now())`,
			s.Username, s.Password, *req.ProfileID, *tenantID); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal import "+s.Username+": "+err.Error())
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	result.Imported = len(toImport)
	writeJSON(w, http.StatusOK, result)
}
