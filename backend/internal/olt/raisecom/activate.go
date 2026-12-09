package raisecom

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
)

// maxONUID is the highest ONU ID on a Raisecom GPON port.
const maxONUID = 128

// Activation commands, as in the running config of ISCOM6800/6820:
//
//	interface gpon-olt 3/1
//	create gpon-onu 7 sn RCMG00000007 line-profile-id 23 service-profile-id 23
//	interface gpon-onu 3/1/7
//	description 2400000001@contoh.id
//	gpon-onu 3/1/7
//	iphost 1 mode pppoe
//	iphost 1 pppoe username 2400000001@contoh.id password rahasia
const (
	cmdCreateONU      = "create gpon-onu {onu_id} sn {serial} line-profile-id {line} service-profile-id {service}"
	cmdONUInterface   = "interface gpon-onu {port}/{onu_id}"
	cmdONUDescription = "description {description}"
	cmdONUConfigMode  = "gpon-onu {port}/{onu_id}"
	cmdPPPoEMode      = "iphost {iphost} mode pppoe"
	cmdPPPoE          = "iphost {iphost} pppoe username {username} password {password}"
	cmdWrite          = "write"
)

var passwordRe = regexp.MustCompile(`(?i)(\bpassword\s+)\S+`)

// maskPassword hides PPPoE passwords in a transcript.
func maskPassword(s string) string { return passwordRe.ReplaceAllString(s, "${1}******") }

// transcript records the commands sent and what the device answered.
type transcript struct{ b strings.Builder }

func (t *transcript) add(cmd, out string) {
	fmt.Fprintf(&t.b, "> %s\n", maskPassword(cmd))
	if out = strings.TrimSpace(out); out != "" {
		t.b.WriteString(maskPassword(out) + "\n")
	}
}

func (t *transcript) String() string { return t.b.String() }

// ActivateONU creates the ONU on its PON port with the given profiles, then
// sets its description and PPPoE account. The creation table is read first in
// the same session: a serial that is already registered, or an ID in use, is
// refused before anything is configured.
func (d Driver) ActivateONU(ctx context.Context, t olt.Target, req olt.ActivateRequest) (olt.ActivateResult, error) {
	s, cfg, err := d.open(ctx, t)
	if err != nil {
		return olt.ActivateResult{}, err
	}
	defer s.Close()
	var tr transcript
	res := olt.ActivateResult{}

	creation, err := s.Run(cfg.CmdCreation)
	if err != nil {
		return res, err
	}
	rows, _, err := parseCreationWithConfig(creation, cfg)
	if err != nil {
		return res, fmt.Errorf("tabel ONU terdaftar tidak terbaca: %w", err)
	}
	id, err := chooseONUID(rows, req)
	if err != nil {
		return finish(res, &tr, err)
	}

	run := func(cmd string) (string, error) {
		out, err := s.Run(cmd)
		if err != nil {
			return "", err
		}
		tr.add(cmd, out)
		if isCLIError(out, cfg) {
			return out, fmt.Errorf("perintah %q ditolak OLT: %s", maskPassword(cmd), snippet(maskPassword(out)))
		}
		return out, nil
	}
	iphost := req.PPPoEIPHost
	if iphost == 0 {
		iphost = 1
	}
	fill := strings.NewReplacer(
		"{iphost}", strconv.Itoa(iphost),
		"{port}", req.PONPort,
		"{onu_id}", strconv.Itoa(id),
		"{serial}", req.Serial,
		"{line}", strconv.Itoa(req.LineProfile),
		"{service}", strconv.Itoa(req.ServiceProfile),
		"{description}", req.Description,
		"{username}", req.PPPoEUsername,
		"{password}", req.PPPoEPassword,
	).Replace

	if cfg.CmdConfig != "" {
		if _, err := run(cfg.CmdConfig); err != nil {
			return finish(res, &tr, err)
		}
	}
	// Leaves config mode whatever happened, so the session ends cleanly.
	end := func() {
		if cfg.CmdEnd != "" {
			if out, err := s.Run(cfg.CmdEnd); err == nil {
				tr.add(cfg.CmdEnd, out)
			}
		}
	}
	if _, err := run(fill(cfg.CmdInterface)); err != nil {
		end()
		return finish(res, &tr, err)
	}
	if _, err := run(fill(cmdCreateONU)); err != nil {
		end()
		return finish(res, &tr, err)
	}
	res.ONUID = id

	// The ONU exists from here: a failure below is reported with its ID.
	steps := []string{cfg.CmdExit}
	if req.Description != "" {
		steps = append(steps, fill(cmdONUInterface), fill(cmdONUDescription), cfg.CmdExit)
	}
	if req.PPPoEUsername != "" {
		steps = append(steps, fill(cmdONUConfigMode))
		if req.SetPPPoEMode {
			steps = append(steps, fill(cmdPPPoEMode))
		}
		steps = append(steps, fill(cmdPPPoE), cfg.CmdExit)
	}
	for _, cmd := range steps {
		if cmd == "" {
			continue
		}
		if _, err := run(cmd); err != nil {
			end()
			return finish(res, &tr, err)
		}
	}
	end()

	// Confirm the ONU is listed with its serial.
	after, err := s.Run(cfg.CmdCreation)
	if err != nil {
		return finish(res, &tr, fmt.Errorf("ONU dibuat, tetapi gagal membaca ulang tabel: %w", err))
	}
	rows, _, err = parseCreationWithConfig(after, cfg)
	if err != nil {
		return finish(res, &tr, fmt.Errorf("ONU dibuat, tetapi tabel tidak terbaca: %w", err))
	}
	key := req.PONPort + "/" + strconv.Itoa(id)
	if r, ok := rows[key]; !ok || !strings.EqualFold(r.serial, req.Serial) {
		return finish(res, &tr, fmt.Errorf("perintah diterima, tetapi %s tidak muncul sebagai %s di OLT", req.Serial, key))
	}

	if req.Save {
		if _, err := run(cmdWrite); err != nil {
			return finish(res, &tr, fmt.Errorf("ONU aktif, tetapi gagal menyimpan konfigurasi: %w", err))
		}
	}
	return finish(res, &tr, nil)
}

func finish(res olt.ActivateResult, tr *transcript, err error) (olt.ActivateResult, error) {
	res.Transcript = tr.String()
	return res, err
}

// ErrAlreadyRegistered: the serial is already created on the OLT.
var ErrAlreadyRegistered = errors.New("serial sudah terdaftar di OLT")

// chooseONUID checks the request against the creation table, keyed by
// "port/id", and returns the ID to create.
func chooseONUID(rows map[string]creationRow, req olt.ActivateRequest) (int, error) {
	used := map[int]bool{}
	prefix := req.PONPort + "/"
	for key, r := range rows {
		if strings.EqualFold(r.serial, req.Serial) {
			return 0, fmt.Errorf("%w sebagai %s", ErrAlreadyRegistered, key)
		}
		if rest, ok := strings.CutPrefix(key, prefix); ok {
			if n, err := strconv.Atoi(rest); err == nil {
				used[n] = true
			}
		}
	}
	if req.ONUID != 0 {
		if req.ONUID < 1 || req.ONUID > maxONUID {
			return 0, fmt.Errorf("ID ONU harus 1-%d", maxONUID)
		}
		if used[req.ONUID] {
			return 0, fmt.Errorf("ID ONU %s/%d sudah dipakai", req.PONPort, req.ONUID)
		}
		return req.ONUID, nil
	}
	for id := 1; id <= maxONUID; id++ {
		if !used[id] {
			return id, nil
		}
	}
	return 0, fmt.Errorf("port %s penuh: semua ID 1-%d terpakai", req.PONPort, maxONUID)
}

var _ olt.Activator = Driver{}
