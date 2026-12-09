package raisecom

import (
	"fmt"
	"regexp"
	"strings"

	"radius/backend/internal/olt"
	"radius/backend/internal/telnet"
)

var (
	// " Interface           Register                 SN                  Password    LOID    CheckCode"
	illegalHeaderRe = regexp.MustCompile(`(?i)^Interface\s+Register\s+SN\b`)
	// " gpon-olt-2/0/15     2026-11-18 14:30:58      RCMG3AC00FF3        --          --      --"
	// The register time may be dashes on ONUs that never got that far.
	illegalRowRe = regexp.MustCompile(`^\S*?(\d+(?:/\d+)+)\s+(\d{4}-\d{2}-\d{2}[ ,]\d{2}:\d{2}:\d{2}|-+)\s+(\S+)(?:\s+(\S+))?(?:\s+(\S+))?`)
)

func readIllegalONUs(s *telnet.Session, cfg Config) ([]olt.IllegalONU, error) {
	out, err := s.Run(cfg.CmdIllegalONU)
	if err != nil {
		return nil, err
	}
	return parseIllegalONUs(out, cfg)
}

// parseIllegalONUs reads the illegal-ONU table. Without a table header, an
// output the CLI flags as an error fails, so the stored list is kept; any other
// output (a "none found" notice) means there are no illegal ONUs.
func parseIllegalONUs(out string, cfg Config) ([]olt.IllegalONU, error) {
	list := []olt.IllegalONU{}
	found := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if !found {
			found = illegalHeaderRe.MatchString(line)
			continue
		}
		m := illegalRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		list = append(list, olt.IllegalONU{
			PONPort:      m[1],
			Serial:       m[3],
			LOID:         cleanCell(m[5]),
			RegisteredAt: strings.Replace(cleanCell(m[2]), ",", " ", 1),
		})
	}
	if !found && cfg.CLIErrorRe != nil && cfg.CLIErrorRe.MatchString(out) {
		return nil, fmt.Errorf("output %q ditolak perangkat: %q", cfg.CmdIllegalONU, snippet(out))
	}
	return list, nil
}
