package store

import (
	"regexp"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
)

// Values derived from each ONU when its snapshot is written, so that paging,
// sorting and search do not recompute them for every row on every request.

// OLT descriptions left at a placeholder are treated as no client name.
var placeholderDescription = regexp.MustCompile(`(?i)^(n/?a|-+|none|null)$`)

// IsRaisecomSerial: Raisecom ONU serials start with "RCM", either as text or hex-encoded
// ("52434D..."), which some OLTs print instead.
func IsRaisecomSerial(serial string) bool {
	s := strings.ToUpper(strings.TrimSpace(serial))
	return strings.HasPrefix(s, "RCM") || strings.HasPrefix(s, "52434D")
}

// clientName mirrors clientName in the frontend. A Raisecom ONU is named by its
// PPPoE username, since that is what its OLT config carries; every other ONU
// (C-Data's, whose PPPoE the OLT cannot read) by its OLT description. Either
// falls back to the other, and a placeholder description counts as empty.
func clientName(n olt.ONU) string {
	d := strings.TrimSpace(n.Description)
	desc := d
	if placeholderDescription.MatchString(d) {
		desc = ""
	}
	first, second := desc, n.PPPoEUsername
	if IsRaisecomSerial(n.Serial) {
		first, second = n.PPPoEUsername, desc
	}
	if first != "" {
		return first
	}
	if second != "" {
		return second
	}
	return d
}

// searchText is the lowercased text a search matches, apart from the OLT name.
func searchText(n olt.ONU) string {
	return strings.ToLower(strings.Join([]string{
		n.PONPort + "/" + strconv.Itoa(n.ONUID), n.Serial, n.DeviceType, n.Description, n.PPPoEUsername, n.LastDownReason,
	}, " "))
}

// ponKey zero-pads each number in a port, so "1/1/2" sorts before "1/1/10"
// with a plain byte comparison.
func ponKey(port string) string {
	parts := strings.Split(port, "/")
	for i, p := range parts {
		if _, err := strconv.Atoi(p); err == nil && len(p) < 6 {
			parts[i] = strings.Repeat("0", 6-len(p)) + p
		}
	}
	return strings.Join(parts, "/")
}
