package raisecom

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
	"radius/backend/internal/telnet"
)

// Raisecom prints nothing when a config command succeeds, so any output that
// looks like a complaint means the command was refused.
var cliErrorRe = regexp.MustCompile(`(?i)error|invalid|unknown|incomplete|ambiguous|fail|not exist|denied|\^|^\s*%`)

// cliInfoRe matches informational notices from the device that start with '%'
// but are not errors (e.g. entering config mode).
var cliInfoRe = regexp.MustCompile(`(?i)enter configuration node`)

func isCLIError(out string, cfg Config) bool {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || cfg.CLIInfoRe.MatchString(line) {
			continue
		}
		if cfg.CLIErrorRe.MatchString(line) {
			return true
		}
	}
	return false
}

// DeleteOfflineONUs removes ONUs from the OLT configuration with
// the configured delete command under their PON interface. The ONU tables are read again
// in the same session, so an ONU that came back online, or whose ID now belongs
// to another serial, is skipped. The running configuration is not saved.
func (d Driver) DeleteOfflineONUs(ctx context.Context, t olt.Target, refs []olt.ONURef) ([]olt.DeleteOutcome, error) {
	cfg := d.cfg()
	s, err := telnet.Dial(ctx, t.Addr)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if err := s.Login(t.Username, t.Password); err != nil {
		return nil, err
	}
	if cfg.NeedEnable {
		if err := s.Enable(t.Password); err != nil {
			return nil, err
		}
	}
	online, err := s.Run(cfg.CmdOnline)
	if err != nil {
		return nil, err
	}
	creation, err := s.Run(cfg.CmdCreation)
	if err != nil {
		return nil, err
	}
	current, err := parseWithConfig(online, creation, cfg)
	if err != nil {
		return nil, err
	}

	outcomes, approved := checkDeletable(refs, current)
	if len(approved) == 0 {
		return outcomes, nil
	}
	if cfg.CmdConfig != "" {
		if out, err := s.Run(cfg.CmdConfig); err != nil {
			return nil, err
		} else if isCLIError(out, cfg) {
			return nil, fmt.Errorf("perintah config ditolak: %s", snippet(out))
		}
	}
	for _, port := range sortedPorts(approved) {
		if cfg.CmdInterface != "" {
			ifCmd := strings.ReplaceAll(cfg.CmdInterface, "{port}", port)
			out, err := s.Run(ifCmd)
			if err != nil {
				return nil, err
			}
			if isCLIError(out, cfg) {
				for _, i := range approved[port] {
					outcomes[i].Error = "port PON ditolak perangkat: " + snippet(out)
				}
				continue
			}
		}
		for _, i := range approved[port] {
			delCmd := strings.NewReplacer(
				"{onu_id}", strconv.Itoa(outcomes[i].ONUID),
				"{port}", port,
			).Replace(cfg.CmdDeleteONU)
			out, err := s.Run(delCmd)
			if err != nil {
				return nil, err
			}
			if isCLIError(out, cfg) {
				outcomes[i].Error = "ditolak perangkat: " + snippet(out)
			}
		}
		if cfg.CmdExit != "" {
			if _, err := s.Run(cfg.CmdExit); err != nil {
				return nil, err
			}
		}
	}
	if cfg.CmdEnd != "" {
		if _, err := s.Run(cfg.CmdEnd); err != nil {
			return nil, err
		}
	}
	return outcomes, nil
}

// checkDeletable compares the request with the device's current tables. It
// returns an outcome per request, and the indexes of the ones that may be
// deleted, grouped by PON port.
func checkDeletable(refs []olt.ONURef, current []olt.ONU) ([]olt.DeleteOutcome, map[string][]int) {
	byID := make(map[string]olt.ONU, len(current))
	for _, n := range current {
		byID[n.PONPort+"/"+strconv.Itoa(n.ONUID)] = n
	}
	outcomes := make([]olt.DeleteOutcome, len(refs))
	approved := map[string][]int{}
	for i, ref := range refs {
		outcomes[i].ONURef = ref
		n, ok := byID[ref.PONPort+"/"+strconv.Itoa(ref.ONUID)]
		switch {
		case !ok:
			outcomes[i].Error = "sudah tidak ada di OLT"
		case !strings.EqualFold(n.Serial, ref.Serial):
			outcomes[i].Error = fmt.Sprintf("serial di OLT sekarang %s, bukan %s; dilewati", n.Serial, ref.Serial)
		case n.Status != olt.StatusOffline:
			outcomes[i].Error = "status di OLT sekarang " + string(n.Status) + "; dilewati"
		default:
			approved[ref.PONPort] = append(approved[ref.PONPort], i)
		}
	}
	return outcomes, approved
}

func sortedPorts(m map[string][]int) []string {
	ports := make([]string, 0, len(m))
	for p := range m {
		ports = append(ports, p)
	}
	slices.Sort(ports)
	return ports
}
