package cdata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
)

// DefaultCmdDeleteONU runs inside "interface gpon <F/S>": "ont delete <P> <ONT ID>".
const DefaultCmdDeleteONU = "ont delete {pon} {id}"

var _ olt.Deleter = Driver{}

// DeleteOfflineONUs removes ONUs from the OLT configuration: "config", then
// per frame/slot "interface gpon <F/S>", "ont delete <P> <ID>" per ONU and
// "exit". The ONT table is read again in the same session first, so an ONU
// that came back online, or whose ID now belongs to another serial, is
// skipped. The running configuration is not saved.
func (d Driver) DeleteOfflineONUs(ctx context.Context, t olt.Target, refs []olt.ONURef) ([]olt.DeleteOutcome, error) {
	s, cfg, current, err := d.status(ctx, t)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if cfg.CmdDeleteONU == "" {
		return nil, fmt.Errorf("command hapus ONU C-Data belum diatur di template")
	}
	errRe := cfg.CLIErrorRe
	if errRe == nil {
		errRe = defaultCLIErrorRe
	}

	outcomes, approved := checkDeletable(refs, current)
	if len(approved) == 0 {
		return outcomes, nil
	}
	if out, err := s.Run(cfg.CmdConfig); err != nil {
		return nil, err
	} else if isCLIError(out, errRe) {
		return nil, fmt.Errorf("perintah config ditolak: %s", snippet(out))
	}
	for _, fs := range sortedKeys(approved) {
		out, err := s.Run(strings.ReplaceAll(cfg.CmdInterface, "{fs}", fs))
		if err != nil {
			return nil, err
		}
		if isCLIError(out, errRe) {
			for _, i := range approved[fs] {
				outcomes[i].Error = "interface GPON ditolak perangkat: " + snippet(out)
			}
			continue
		}
		for _, i := range approved[fs] {
			_, pon, _ := splitPort(outcomes[i].PONPort)
			out, err := s.Run(formatCmd(cfg.CmdDeleteONU, fs, pon, strconv.Itoa(outcomes[i].ONUID)))
			if err != nil {
				return nil, err
			}
			if isCLIError(out, errRe) {
				outcomes[i].Error = "ditolak perangkat: " + snippet(out)
			}
		}
		if _, err := s.Run(cfg.CmdExit); err != nil {
			return nil, err
		}
	}
	return outcomes, nil
}

// checkDeletable compares the request with the device's current ONT table. It
// returns an outcome per request, and the indexes of the ones that may be
// deleted, grouped by frame/slot.
func checkDeletable(refs []olt.ONURef, current []olt.ONU) ([]olt.DeleteOutcome, map[string][]int) {
	byKey := make(map[string]olt.ONU, len(current))
	for _, n := range current {
		byKey[onuKey(n.PONPort, n.ONUID)] = n
	}
	outcomes := make([]olt.DeleteOutcome, len(refs))
	approved := map[string][]int{}
	for i, ref := range refs {
		outcomes[i].ONURef = ref
		n, ok := byKey[onuKey(ref.PONPort, ref.ONUID)]
		fs, _, portOK := splitPort(ref.PONPort)
		switch {
		case !portOK:
			outcomes[i].Error = "format port PON tidak dikenal: " + ref.PONPort
		case !ok:
			outcomes[i].Error = "sudah tidak ada di OLT"
		case !strings.EqualFold(n.Serial, ref.Serial):
			outcomes[i].Error = fmt.Sprintf("serial di OLT sekarang %s, bukan %s; dilewati", n.Serial, ref.Serial)
		case n.Status != olt.StatusOffline:
			outcomes[i].Error = "status di OLT sekarang " + string(n.Status) + "; dilewati"
		default:
			approved[fs] = append(approved[fs], i)
		}
	}
	return outcomes, approved
}
