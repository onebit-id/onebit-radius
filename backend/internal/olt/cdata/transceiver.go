package cdata

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
	"radius/backend/internal/telnet"
)

const (
	DefaultCmdConfig      = "config"
	DefaultCmdInterface   = "interface gpon {fs}"
	DefaultCmdTransceiver = "show ont optical-info {pon} all"
	DefaultCmdExit        = "exit"
	// "ONT    Rx power     Tx power     OLT Rx ONT    Temperature    Voltage     Current"
	DefaultTransceiverHeaderRe = `(?i)^ONT\s+Rx\s+power`
	// "3      -20.32       1.60         -31.55        34.29          3.30        10.45"
	// Columns: ONT ID, ONU Rx (dBm), ONU Tx (dBm), OLT Rx (dBm), temperature (C), voltage (V), current (mA).
	DefaultTransceiverRowRe = `^(?P<id>\d+)\s+(?P<rx>\S+)\s+(?P<tx>\S+)\s+\S+\s+(?P<temp>\S+)\s+(?P<volt>\S+)\s+(?P<bias>\S+)\s*$`
)

// readTransceivers enters config mode, then each frame/slot's GPON interface,
// and reads every PON port on it. Readings found so far are kept on error.
func readTransceivers(s *telnet.Session, cfg Config, onus []olt.ONU) error {
	return readTransceiversAndConfigs(s, cfg, onus, nil)
}

// readTransceiversAndConfigs enters config mode, then each frame/slot's GPON
// interface, reading optical readings and/or ONU WAN configurations. With a
// per-ONU config command, only ONUs whose index is in configFor are read (all
// when configFor is nil).
func readTransceiversAndConfigs(s *telnet.Session, cfg Config, onus []olt.ONU, configFor map[int]bool) error {
	if cfg.CmdTransceiver == "" && cfg.CmdONUConfig == "" {
		return nil
	}

	type onuRef struct {
		index int
		pon   string
		id    int
	}
	fsPorts := map[string]map[string]bool{}
	fsONUs := map[string][]onuRef{}

	for i, n := range onus {
		fs, pon, ok := splitPort(n.PONPort)
		if !ok {
			continue
		}
		if fsPorts[fs] == nil {
			fsPorts[fs] = map[string]bool{}
		}
		fsPorts[fs][pon] = true
		fsONUs[fs] = append(fsONUs[fs], onuRef{index: i, pon: pon, id: n.ONUID})
	}
	if len(fsPorts) == 0 {
		return nil
	}

	if _, err := s.Run(cfg.CmdConfig); err != nil {
		return err
	}
	var failed []string
	for _, fs := range sortedKeys(fsPorts) {
		if _, err := s.Run(strings.ReplaceAll(cfg.CmdInterface, "{fs}", fs)); err != nil {
			failed = append(failed, fmt.Sprintf("interface %s: %v", fs, err))
			continue
		}

		// 1. Optical readings per PON
		if cfg.CmdTransceiver != "" {
			for _, pon := range sortedKeys(fsPorts[fs]) {
				cmd := strings.ReplaceAll(cfg.CmdTransceiver, "{pon}", pon)
				cmd = strings.ReplaceAll(cmd, "{p}", pon)
				out, err := s.Run(cmd)
				if err != nil {
					failed = append(failed, fmt.Sprintf("optical %s/%s: %v", fs, pon, err))
					continue
				}
				readings, err := parseTransceivers(out, cfg)
				if err != nil {
					// One PON with nothing to show must not cost the others.
					failed = append(failed, fmt.Sprintf("optical %s/%s: %v", fs, pon, err))
					continue
				}
				// The PON was read in full: an ONU missing from it has no reading.
				for _, ref := range fsONUs[fs] {
					if ref.pon == pon {
						onus[ref.index].Transceiver = readings[ref.id]
						onus[ref.index].TransceiverRead = true
					}
				}
			}
		}

		// 2. WAN / PPPoE configuration
		if cfg.CmdONUConfig != "" {
			isPerONU := strings.Contains(cfg.CmdONUConfig, "{id}") ||
				strings.Contains(cfg.CmdONUConfig, "{onu}") ||
				strings.Contains(cfg.CmdONUConfig, "{ont_id}")

			if isPerONU {
				for _, ref := range fsONUs[fs] {
					if configFor != nil && !configFor[ref.index] {
						continue
					}
					idStr := strconv.Itoa(ref.id)
					cmd := formatCmd(cfg.CmdONUConfig, fs, ref.pon, idStr)
					out, err := s.Run(cmd)
					if err != nil {
						failed = append(failed, fmt.Sprintf("wan %s/%s/%d: %v", fs, ref.pon, ref.id, err))
						continue
					}
					if isCLIError(out, cfg.CLIErrorRe) {
						continue
					}
					u, ok := parseWANConfig(out, cfg.PPPoEUsernameRe)
					if ok {
						onus[ref.index].PPPoEUsername = u
						onus[ref.index].ConfigRead = true
					} else {
						onus[ref.index].ConfigRead = true
					}
				}
			} else {
				for _, pon := range sortedKeys(fsPorts[fs]) {
					cmd := formatCmd(cfg.CmdONUConfig, fs, pon, "")
					out, err := s.Run(cmd)
					if err != nil {
						failed = append(failed, fmt.Sprintf("wan %s/%s: %v", fs, pon, err))
						continue
					}
					if isCLIError(out, cfg.CLIErrorRe) {
						continue
					}
					configs := parseBulkWANConfigs(out, cfg.PPPoEUsernameRe)
					for _, ref := range fsONUs[fs] {
						if ref.pon == pon {
							if u, ok := configs[ref.id]; ok {
								onus[ref.index].PPPoEUsername = u
								onus[ref.index].ConfigRead = true
							}
						}
					}
				}
			}
		}

		if _, err := s.Run(cfg.CmdExit); err != nil {
			failed = append(failed, fmt.Sprintf("exit interface %s: %v", fs, err))
		}
	}
	if _, err := s.Run(cfg.CmdExit); err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "; "))
	}
	return nil
}

func formatCmd(tpl, fs, pon, id string) string {
	r := strings.NewReplacer(
		"{fs}", fs,
		"{pon}", pon,
		"{p}", pon,
		"{id}", id,
		"{onu}", id,
		"{ont_id}", id,
	)
	return r.Replace(tpl)
}

// parseWANConfig extracts the PPPoE username from a single ONU's WAN config output.
func parseWANConfig(out string, re *regexp.Regexp) (username string, ok bool) {
	if re == nil {
		return "", false
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		m := re.FindStringSubmatch(line)
		if m != nil && len(m) > 1 {
			u := cleanCell(strings.TrimSpace(m[1]))
			if u != "" {
				return u, true
			}
			ok = true
		}
	}
	return "", ok
}

var ontIDRe = regexp.MustCompile(`(?i)\bONT(?:\s+ID)?\s*:\s*(\d+)`)

func parseBulkWANConfigs(out string, re *regexp.Regexp) map[int]string {
	configs := map[int]string{}
	currentID := -1
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if m := ontIDRe.FindStringSubmatch(line); m != nil {
			if id, err := strconv.Atoi(m[1]); err == nil {
				currentID = id
				if _, exists := configs[currentID]; !exists {
					configs[currentID] = ""
				}
			}
			continue
		}
		if currentID < 0 || configs[currentID] != "" {
			continue
		}
		m := re.FindStringSubmatch(line)
		if m != nil && len(m) > 1 {
			configs[currentID] = cleanCell(strings.TrimSpace(m[1]))
		}
	}
	return configs
}

func isCLIError(out string, re *regexp.Regexp) bool {
	if re == nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line != "" && re.MatchString(line) {
			return true
		}
	}
	return false
}

// parseTransceivers maps ONT ID to its readings. The device reports voltage in
// volts; it is stored in millivolts like other vendors.
func parseTransceivers(out string, cfg Config) (map[int]olt.Transceiver, error) {
	re := cfg.TransceiverRowRe
	readings := map[int]olt.Transceiver{}
	found := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if !found {
			found = cfg.TransceiverHeaderRe.MatchString(line)
			continue
		}
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, err := strconv.Atoi(m[re.SubexpIndex("id")])
		if err != nil {
			continue
		}
		tr := olt.Transceiver{
			RxPowerDBm:   number(re, m, "rx", 1),
			TxPowerDBm:   number(re, m, "tx", 1),
			TemperatureC: number(re, m, "temp", 1),
			VoltageMV:    number(re, m, "volt", 1000),
			BiasMA:       number(re, m, "bias", 1),
		}
		if tr != (olt.Transceiver{}) {
			readings[id] = tr
		}
	}
	if !found {
		return nil, fmt.Errorf("output tidak berisi tabel optical-info yang dikenali: %q", snippet(out))
	}
	return readings, nil
}

// number reads a named group as a float times scale; nil when missing or not a
// number (offline ONUs show dashes).
func number(re *regexp.Regexp, m []string, name string, scale float64) *float64 {
	i := re.SubexpIndex(name)
	if i < 0 || i >= len(m) {
		return nil
	}
	v, err := strconv.ParseFloat(m[i], 64)
	if err != nil {
		return nil
	}
	v *= scale
	return &v
}

// splitPort turns "0/2/1" into frame/slot "0/2" and PON "1".
func splitPort(port string) (fs, pon string, ok bool) {
	i := strings.LastIndex(port, "/")
	if i <= 0 {
		return "", "", false
	}
	return port[:i], port[i+1:], true
}

func onuKey(port string, id int) string {
	return port + "/" + strconv.Itoa(id)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
