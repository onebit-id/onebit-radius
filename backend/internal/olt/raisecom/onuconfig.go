package raisecom

import (
	"regexp"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
	"radius/backend/internal/telnet"
)

var (
	// Opens one ONU's block in "show gpon-onu X config" or running-config output.
	onuConfigHeaderRe = regexp.MustCompile(`^gpon-onu\s+(\d+(?:/\d+)+)\s*$`)
	// " iphost 1 pppoe username 2311@isp.id password secret"
	pppoeUsernameRe = regexp.MustCompile(`(?i)\bpppoe\s+username\s+(\S+)`)
)

// readONUConfigs fills PPPoEUsername from ONU config. With {onu} in the command
// it runs once for each ONU listed in which (offline ones too: config outlives
// the link), otherwise once for the whole OLT, which reads every ONU. On a session error the ONUs read so far keep
// their values and the rest stay unread, so the store keeps their old ones.
func readONUConfigs(s *telnet.Session, cfg Config, onus []olt.ONU, which []int) error {
	index := make(map[string]int, len(onus))
	for i, n := range onus {
		index[onuKey(n)] = i
	}
	apply := func(configs map[string]string) {
		for id, username := range configs {
			if i, ok := index[id]; ok {
				onus[i].PPPoEUsername = username
				onus[i].ConfigRead = true
			}
		}
	}

	if !strings.Contains(cfg.CmdONUConfig, "{onu}") {
		out, err := s.Run(cfg.CmdONUConfig)
		if err != nil {
			return err
		}
		configs := parseONUConfigs(out, "", cfg.PPPoEUsernameRe)
		if len(configs) == 0 {
			return nil // unknown output: leave everything unread
		}
		apply(configs)
		// Blocks are only printed for configured ONUs; the rest have none.
		for i := range onus {
			onus[i].ConfigRead = true
		}
		return nil
	}

	for _, i := range which {
		if i < 0 || i >= len(onus) {
			continue
		}
		id := onuKey(onus[i])
		out, err := s.Run(strings.ReplaceAll(cfg.CmdONUConfig, "{onu}", id))
		if err != nil {
			return err
		}
		configs := parseONUConfigs(out, id, cfg.PPPoEUsernameRe)
		if _, ok := configs[id]; !ok {
			// No block for this ONU: a rejected command must not erase the
			// stored username, so only a clean, empty answer counts as read.
			if cfg.CLIErrorRe != nil && cfg.CLIErrorRe.MatchString(out) {
				continue
			}
		}
		onus[i].PPPoEUsername = configs[id]
		onus[i].ConfigRead = true
	}
	return nil
}

// parseONUConfigs maps ONU ID to the first PPPoE username in its config block.
// Lines before any "gpon-onu" header belong to fallbackID, for firmware that
// prints a single ONU's config without the header. ONUs with a block but no
// username map to "".
func parseONUConfigs(out, fallbackID string, usernameRe *regexp.Regexp) map[string]string {
	configs := map[string]string{}
	current := fallbackID
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := onuConfigHeaderRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			current = m[1]
			if _, ok := configs[current]; !ok {
				configs[current] = ""
			}
			continue
		}
		if current == "" || configs[current] != "" {
			continue
		}
		if m := usernameRe.FindStringSubmatch(line); m != nil && len(m) > 1 {
			configs[current] = m[1]
		}
	}
	return configs
}

func onuKey(n olt.ONU) string {
	return n.PONPort + "/" + strconv.Itoa(n.ONUID)
}
