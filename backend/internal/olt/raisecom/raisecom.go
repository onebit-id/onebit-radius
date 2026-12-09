// Package raisecom implements olt.Driver for Raisecom ISCOM OLTs.
package raisecom

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
	"radius/backend/internal/telnet"
)

const (
	cmdOnline      = "show interface gpon-onu online-information"
	cmdCreation    = "show interface gpon-onu creation-information"
	cmdDescription = "show interface gpon-onu description"
	cmdTransceiver = "show gpon-onu transceiver"

	datePattern = `\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2}`
	// Line/service profile ID; ONUs without a profile show "n/a" or dashes.
	profileID = `(?:\d+|n/a|-+)`
)

var (
	onlineHeaderRe      = regexp.MustCompile(`(?i)^ONU\s*ID\s+State\s+Distance`)
	creationHeaderRe    = regexp.MustCompile(`(?i)^ONU\s*ID\s+SN\s+(?:OnuType(?:\([^)]*\))?\s+)?Device\s*Type`)
	descriptionHeaderRe = regexp.MustCompile(`(?i)^ONU\s*ID\s+Description`)
	descriptionRowRe    = regexp.MustCompile(`^(\d+(?:/\d+)+)\s+(.*)$`)
	transceiverHeaderRe = regexp.MustCompile(`(?i)^ONU\s*ID\s+Temp`)
	transceiverRowRe    = regexp.MustCompile(`^(\d+(?:/\d+)+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)$`)
	rowIDRe             = regexp.MustCompile(`^\d+(?:/\d+)+\s`)

	// Distance and dates may be blank or dashes on ONUs that never registered.
	onlineRowRe = regexp.MustCompile(`^(\d+(?:/\d+)+)\s+(\S+)(?:\s+(\d+|-+))?(?:\s+(` + datePattern + `|-+))?(?:\s+(` + datePattern + `|-+))?(?:\s+(.*))?$`)
	// The creation date anchors the row, so a blank device type is still parsed.
	// Firmware differs: some add OnuType/OnuType(Act) before the device type, State after
	// the date, Protectside at the end, and some have no Description column or merge profile IDs.
	creationRowRe = regexp.MustCompile(`^(\d+(?:/\d+)+)\s+(\S+)\s+(.*?)\s*` + datePattern + `\s+(?:[a-zA-Z]\S*\s+)?` + profileID + `\s+(?:\S+\s+` + profileID + `|\S*\d+)\s+\S+(?:\s+(.*))?$`)
	onuTypeRe     = regexp.MustCompile(`(?i)^(?:xgs|xg|g|e)?pon(?:\([^)]*\))?\s+`)
)

var _ olt.DetailFetcher = Driver{}

type Driver struct {
	Config *Config
}

func (d Driver) FetchONUs(ctx context.Context, t olt.Target) ([]olt.ONU, error) {
	snap, err := d.FetchSnapshot(ctx, t)
	return snap.ONUs, err
}

// FetchSnapshot reads status and every detail in one session. The poller uses
// FetchStatus and FetchDetails instead, since the details can take minutes.
func (d Driver) FetchSnapshot(ctx context.Context, t olt.Target) (olt.Snapshot, error) {
	s, cfg, err := d.open(ctx, t)
	if err != nil {
		return olt.Snapshot{}, err
	}
	defer s.Close()
	snap, err := readStatus(s, cfg, t.Addr)
	if err != nil {
		return olt.Snapshot{}, err
	}
	all := make([]int, len(snap.ONUs))
	for i := range all {
		all[i] = i
	}
	if err := readDetails(s, cfg, olt.DetailRequest{ONUs: snap.ONUs, ReadConfig: all}); err != nil {
		log.Printf("raisecom %s: detail ONU dilewati sebagian: %v", t.Addr, err)
	}
	return snap, nil
}

// FetchStatus reads the ONU tables, illegal ONUs and the clock, but not the
// optical readings or ONU config.
func (d Driver) FetchStatus(ctx context.Context, t olt.Target) (olt.Snapshot, error) {
	s, cfg, err := d.open(ctx, t)
	if err != nil {
		return olt.Snapshot{}, err
	}
	defer s.Close()
	return readStatus(s, cfg, t.Addr)
}

// FetchDetails reads optical readings for all of req.ONUs and config for those
// in req.ReadConfig. "show gpon-onu transceiver" alone takes over seven
// minutes on an OLT with ~2800 ONUs.
func (d Driver) FetchDetails(ctx context.Context, t olt.Target, req olt.DetailRequest) error {
	s, cfg, err := d.open(ctx, t)
	if err != nil {
		return err
	}
	defer s.Close()
	return readDetails(s, cfg, req)
}

func (d Driver) open(ctx context.Context, t olt.Target) (*telnet.Session, Config, error) {
	cfg := d.cfg()
	s, err := telnet.Dial(ctx, t.Addr)
	if err != nil {
		return nil, cfg, err
	}
	if err := s.Login(t.Username, t.Password); err != nil {
		s.Close()
		return nil, cfg, err
	}
	if cfg.NeedEnable {
		if err := s.Enable(t.Password); err != nil {
			s.Close()
			return nil, cfg, err
		}
	}
	return s, cfg, nil
}

func readStatus(s *telnet.Session, cfg Config, addr string) (olt.Snapshot, error) {
	online, err := s.Run(cfg.CmdOnline)
	if err != nil {
		return olt.Snapshot{}, err
	}
	creation, err := s.Run(cfg.CmdCreation)
	if err != nil {
		return olt.Snapshot{}, err
	}
	onus, err := parseWithConfig(online, creation, cfg)
	if err != nil {
		return olt.Snapshot{}, err
	}
	snap := olt.Snapshot{ONUs: onus}
	if cfg.CmdDescription != "" && !hasDescriptionColumn(creation) {
		out, err := s.Run(cfg.CmdDescription)
		if err != nil {
			return olt.Snapshot{}, err
		}
		descriptions, err := parseDescriptionsWithConfig(out, cfg)
		if err != nil {
			// Status matters more than names: a firmware without this command
			// must not lose ONU monitoring.
			log.Printf("raisecom %s: nama klien dilewati: %v", addr, err)
		} else {
			applyDescriptions(onus, descriptions)
		}
	}
	// Likewise for illegal ONUs and the clock; these run last so that a
	// session lost here cannot cost the tables above.
	if cfg.CmdIllegalONU != "" {
		illegal, err := readIllegalONUs(s, cfg)
		if err != nil {
			log.Printf("raisecom %s: ONU ilegal dilewati: %v", addr, err)
		} else {
			snap.Illegal, snap.IllegalRead = illegal, true
		}
	}
	if cfg.CmdClock != "" {
		if clock, err := readClock(s, cfg); err != nil {
			log.Printf("raisecom %s: jam OLT dilewati: %v", addr, err)
		} else {
			snap.DeviceClock = &clock
		}
	}
	return snap, nil
}

// readDetails reads optical readings, then config. Readings found before an
// error are kept and marked read.
func readDetails(s *telnet.Session, cfg Config, req olt.DetailRequest) error {
	onus := req.ONUs
	if cfg.CmdTransceiver != "" {
		transceivers, err := readTransceiversWithConfig(s, cfg, onus)
		for i := range onus {
			// After a complete read, an ONU missing from the table has none.
			if tr, ok := transceivers[onuKey(onus[i])]; ok || err == nil {
				onus[i].Transceiver, onus[i].TransceiverRead = tr, true
			}
		}
		if err != nil {
			return fmt.Errorf("transceiver: %w", err)
		}
	}
	if cfg.CmdONUConfig != "" {
		if err := readONUConfigs(s, cfg, onus, req.ReadConfig); err != nil {
			return fmt.Errorf("config ONU: %w", err)
		}
	}
	return nil
}

func readTransceiversWithConfig(s *telnet.Session, cfg Config, onus []olt.ONU) (map[string]olt.Transceiver, error) {
	if strings.Contains(cfg.CmdTransceiver, "{onu}") {
		rows := map[string]olt.Transceiver{}
		for _, n := range onus {
			if n.Status != olt.StatusOnline {
				continue
			}
			id := n.PONPort + "/" + strconv.Itoa(n.ONUID)
			cmd := strings.ReplaceAll(cfg.CmdTransceiver, "{onu}", id)
			out, err := s.Run(cmd)
			if err != nil {
				return rows, err
			}
			parsed, err := parseTransceiversWithConfig(out, cfg)
			if err != nil {
				continue
			}
			for k, v := range parsed {
				rows[k] = v
			}
		}
		return rows, nil
	}
	out, err := s.Run(cfg.CmdTransceiver)
	if err != nil {
		return nil, err
	}
	return parseTransceiversWithConfig(out, cfg)
}

func parseTransceivers(out string) (map[string]olt.Transceiver, error) {
	return parseTransceiversWithConfig(out, DefaultConfig())
}

// parseTransceiversWithConfig reads the optical table. The device prints -30.0 dBm as a
// placeholder when it could not read the module, so power only counts as a
// reading when at least one of the module's other values is present.
func parseTransceiversWithConfig(out string, cfg Config) (map[string]olt.Transceiver, error) {
	rows := map[string]olt.Transceiver{}
	err := eachRow(out, cfg.CmdTransceiver, cfg.TransceiverHeaderRe, func(line string) error {
		m := cfg.TransceiverRowRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("baris %q tidak dikenali", line)
		}
		values := make([]*float64, 5)
		for i, cell := range m[2:] {
			if cleanCell(cell) == "" {
				continue
			}
			v, err := strconv.ParseFloat(cell, 64)
			if err != nil {
				return fmt.Errorf("baris %q tidak dikenali", line)
			}
			values[i] = &v
		}
		tr := olt.Transceiver{TemperatureC: values[0], VoltageMV: values[1], BiasMA: values[2]}
		if tr != (olt.Transceiver{}) {
			tr.TxPowerDBm, tr.RxPowerDBm = values[3], values[4]
		}
		rows[m[1]] = tr
		return nil
	})
	return rows, err
}

// hasDescriptionColumn reports whether the creation table already holds client
// names. Header lines are joined because long lines can wrap mid-word.
func hasDescriptionColumn(creation string) bool {
	return strings.Contains(creationHeaderText(creation), "description")
}

func hasProtectsideColumn(creation string) bool {
	return strings.Contains(creationHeaderText(creation), "protectside")
}

func creationHeaderText(creation string) string {
	var header strings.Builder
	for _, line := range strings.Split(creation, "\n") {
		if isSeparator(line) {
			break
		}
		header.WriteString(line)
	}
	return strings.ToLower(header.String())
}

func parseDescriptions(out string) (map[string]string, error) {
	return parseDescriptionsWithConfig(out, DefaultConfig())
}

func parseDescriptionsWithConfig(out string, cfg Config) (map[string]string, error) {
	descriptions := map[string]string{}
	err := eachRow(out, cfg.CmdDescription, cfg.DescriptionHeaderRe, func(line string) error {
		m := cfg.DescriptionRowRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("baris %q tidak dikenali", line)
		}
		descriptions[m[1]] = cleanCell(m[2])
		return nil
	})
	return descriptions, err
}

func applyDescriptions(onus []olt.ONU, descriptions map[string]string) {
	for i := range onus {
		onus[i].Description = descriptions[onus[i].PONPort+"/"+strconv.Itoa(onus[i].ONUID)]
	}
}

type onlineRow struct {
	state, login, logout, reason string
	distance                     *int
}

type creationRow struct {
	serial, deviceType, description string
}

func parse(onlineOut, creationOut string) ([]olt.ONU, error) {
	return parseWithConfig(onlineOut, creationOut, DefaultConfig())
}

// parseWithConfig joins both tables on ONU ID. An ONU missing from the online table is
// kept with unknown status, because its real state was not reported.
func parseWithConfig(onlineOut, creationOut string, cfg Config) ([]olt.ONU, error) {
	online, onlineOrder, err := parseOnlineWithConfig(onlineOut, cfg)
	if err != nil {
		return nil, err
	}
	creation, creationOrder, err := parseCreationWithConfig(creationOut, cfg)
	if err != nil {
		return nil, err
	}
	noProtectside := !hasProtectsideColumn(creationOut)
	onus := make([]olt.ONU, 0, len(onlineOrder))
	for _, id := range onlineOrder {
		o := online[id]
		c := creation[id]
		n, err := newONU(id)
		if err != nil {
			return nil, err
		}
		n.Status, n.RawState = mapState(o.state), o.state
		n.DistanceM, n.LastLoginAt, n.LastDownAt, n.LastDownReason = o.distance, o.login, o.logout, o.reason
		n.Serial, n.DeviceType = c.serial, c.deviceType
		if noProtectside {
			n.Description = c.description
		}
		onus = append(onus, n)
	}
	for _, id := range creationOrder {
		if _, seen := online[id]; seen {
			continue
		}
		c := creation[id]
		n, err := newONU(id)
		if err != nil {
			return nil, err
		}
		n.Status = olt.StatusUnknown
		n.Serial, n.DeviceType = c.serial, c.deviceType
		if noProtectside {
			n.Description = c.description
		}
		onus = append(onus, n)
	}
	return onus, nil
}

func parseOnline(out string) (map[string]onlineRow, []string, error) {
	return parseOnlineWithConfig(out, DefaultConfig())
}

func parseOnlineWithConfig(out string, cfg Config) (map[string]onlineRow, []string, error) {
	rows := map[string]onlineRow{}
	var order []string
	err := eachRow(out, cfg.CmdOnline, cfg.OnlineHeaderRe, func(line string) error {
		m := cfg.OnlineRowRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("baris %q tidak dikenali", line)
		}
		if _, dup := rows[m[1]]; dup {
			return fmt.Errorf("ONU %s muncul dua kali", m[1])
		}
		row := onlineRow{state: m[2], login: normalizeDate(m[4]), logout: normalizeDate(m[5]), reason: cleanCell(m[6])}
		if d, err := strconv.Atoi(m[3]); err == nil {
			row.distance = &d
		}
		rows[m[1]] = row
		order = append(order, m[1])
		return nil
	})
	return rows, order, err
}

func parseCreation(out string) (map[string]creationRow, []string, error) {
	return parseCreationWithConfig(out, DefaultConfig())
}

func parseCreationWithConfig(out string, cfg Config) (map[string]creationRow, []string, error) {
	rows := map[string]creationRow{}
	var order []string
	hasDescCol := hasDescriptionColumn(out)
	dateRe := regexp.MustCompile(datePattern)
	err := eachRow(out, cfg.CmdCreation, cfg.CreationHeaderRe, func(line string) error {
		m := cfg.CreationRowRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("baris %q tidak dikenali", line)
		}
		if _, dup := rows[m[1]]; dup {
			return fmt.Errorf("ONU %s muncul dua kali", m[1])
		}
		desc := cleanCell(m[4])
		if desc == "" && hasDescCol {
			desc = extractMergedDescription(line, dateRe)
		}
		rows[m[1]] = creationRow{
			serial:      m[2],
			deviceType:  cleanCell(onuTypeRe.ReplaceAllString(m[3], "")),
			description: desc,
		}
		order = append(order, m[1])
		return nil
	})
	return rows, order, err
}

// extractMergedDescription handles cases on Raisecom OLTs where a 16-character
// profile name fills the column without trailing spaces and directly abuts the
// description (e.g. "SERV-CONTOHNET-1200000011@contohnet.id").
func extractMergedDescription(line string, dateRe *regexp.Regexp) string {
	loc := dateRe.FindStringIndex(line)
	if loc == nil {
		return ""
	}
	fields := strings.Fields(line[loc[1]:])
	if len(fields) == 0 {
		return ""
	}
	// Skip optional state token (e.g. "active") if followed by profile columns.
	if isAlphaOnly(fields[0]) && len(fields) > 1 && strings.ContainsAny(fields[1], "0123456789") {
		fields = fields[1:]
	}
	// Case with standard 4 profile tokens (LP_ID, LP_Name, SP_ID, SP_Name, ...Desc).
	if len(fields) >= 5 && isDigitOnly(fields[0]) && isDigitOnly(fields[2]) {
		return strings.Join(fields[4:], " ")
	}
	// Case with merged profile tokens (e.g. [23, LINE-CONTOHNET-123, SERV-CONTOHNET-1200000011@contohnet.id]).
	// Profile names on Raisecom CLI occupy a column width of 16 characters.
	if len(fields) >= 3 {
		tok := fields[2]
		if len(tok) > 16 {
			return strings.TrimSpace(strings.Join(append([]string{tok[16:]}, fields[3:]...), " "))
		}
		if len(fields) >= 4 {
			return strings.Join(fields[3:], " ")
		}
	}
	return ""
}

func isAlphaOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

func isDigitOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// eachRow calls fn for every data row after the table header. Other lines, such
// as separators and footers, are skipped. Missing headers are an error, so an
// error message from the device is never mistaken for an empty ONU list.
//
// Some firmware hard-wraps long lines at the terminal width, even mid-word. A
// row that fills the width is rejoined with the lines after it, without adding
// spaces. The first separator line reveals the width, because it wraps too.
func eachRow(out, cmd string, header *regexp.Regexp, fn func(string) error) error {
	lines := strings.Split(out, "\n")
	width := tableWidth(lines)
	found := false
	for i := 0; i < len(lines); i++ {
		if !found {
			found = header.MatchString(strings.TrimSpace(lines[i]))
			continue
		}
		if !isRow(lines[i]) {
			continue
		}
		row := lines[i]
		for last := row; len(last) == width && i+1 < len(lines) && isContinuation(lines[i+1]); {
			i++
			last = lines[i]
			row += last
		}
		if err := fn(strings.TrimSpace(row)); err != nil {
			return fmt.Errorf("output %q: %w", cmd, err)
		}
	}
	if !found {
		return fmt.Errorf("output %q tidak berisi tabel yang dikenali: %q", cmd, snippet(out))
	}
	return nil
}

func isRow(line string) bool {
	return rowIDRe.MatchString(strings.TrimSpace(line))
}

func isSeparator(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && strings.Trim(trimmed, "-") == ""
}

func isContinuation(line string) bool {
	return strings.TrimSpace(line) != "" && !isRow(line) && !isSeparator(line)
}

func tableWidth(lines []string) int {
	for _, line := range lines {
		if isSeparator(line) {
			return len(line)
		}
	}
	return 0
}

func newONU(id string) (olt.ONU, error) {
	i := strings.LastIndex(id, "/")
	onuID, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return olt.ONU{}, fmt.Errorf("ONU ID %q tidak valid: %w", id, err)
	}
	return olt.ONU{PONPort: id[:i], ONUID: onuID}, nil
}

func mapState(state string) olt.Status {
	switch strings.ToLower(state) {
	case "online":
		return olt.StatusOnline
	case "offline":
		return olt.StatusOffline
	default:
		return olt.StatusUnknown
	}
}

func normalizeDate(s string) string {
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "0000-") {
		return ""
	}
	return strings.Replace(s, ",", " ", 1)
}

func cleanCell(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "-") == "" {
		return ""
	}
	return s
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
