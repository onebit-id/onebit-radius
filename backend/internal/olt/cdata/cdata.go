// Package cdata reads ONU state from C-Data OLTs over telnet: status from the
// "show ont info all" table, optical readings per PON from "show ont
// optical-info <P> all" inside "interface gpon <F/S>".
package cdata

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
	DefaultCmdONUs = "show ont info all"
	// "  F/S P   Channel    ONT    SN    Control  Run  ..."
	DefaultHeaderRe = `(?i)^F/S\s+P\s+`
	// "  0/2 1      -       1      CDTC5071C6E5     Active   Online  success   match     dying-gasp 2672@broadband"
	DefaultRowRe = `^(?P<fs>\d+/\d+)\s+(?P<pon>\d+)\s+\S+\s+(?P<id>\d+)\s+(?P<sn>\S+)\s+\S+\s+(?P<state>\S+)\s+\S+\s+\S+\s+(?P<reason>\S+)(?:\s+(?P<desc>.*?))?\s*$`

	DefaultCmdONUConfig    = "show ont wan config {pon} {id}"
	DefaultPPPoEUsernameRe = `(?i)\bPPPoE\s+username\s*:\s*(\S+)`
	DefaultCLIErrorRe      = `(?i)(unknown command|invalid command|error|incomplete|failed)`
)

// Named groups a row regex must define.
var requiredGroups = []string{"pon", "id", "state"}

// Input is a C-Data template; empty fields take the defaults. Optical readings
// are read per PON from inside "interface gpon <F/S>"; an empty CmdTransceiver
// skips them. WAN configurations are read inside the same interface; an empty
// CmdONUConfig skips them.
type Input struct {
	NeedEnable          bool
	CmdONUs             string
	HeaderRe            string
	RowRe               string
	CmdConfig           string
	CmdInterface        string // {fs} is the frame/slot, e.g. "0/2"
	CmdTransceiver      string // {pon} is the PON number, e.g. "1"
	CmdONUConfig        string // {pon} and {id}, e.g. "show ont wan config {pon} {id}"
	CmdExit             string
	CmdDeleteONU        string // {pon} and {id}, run inside the interface
	CmdClock            string // e.g. "show time"; empty skips the clock check
	TransceiverHeaderRe string
	TransceiverRowRe    string
	PPPoEUsernameRe     string
	CLIErrorRe          string
}

type Config struct {
	NeedEnable          bool
	CmdONUs             string
	HeaderRe            *regexp.Regexp
	RowRe               *regexp.Regexp
	CmdConfig           string
	CmdInterface        string
	CmdTransceiver      string
	CmdONUConfig        string
	CmdExit             string
	CmdDeleteONU        string
	CmdClock            string
	TransceiverHeaderRe *regexp.Regexp
	TransceiverRowRe    *regexp.Regexp
	PPPoEUsernameRe     *regexp.Regexp
	CLIErrorRe          *regexp.Regexp
}

type Driver struct{ Config Config }

func NewDriver(in Input) (Driver, error) {
	cfg := Config{
		NeedEnable:     in.NeedEnable,
		CmdONUs:        or(in.CmdONUs, DefaultCmdONUs),
		CmdConfig:      or(in.CmdConfig, DefaultCmdConfig),
		CmdInterface:   or(in.CmdInterface, DefaultCmdInterface),
		CmdTransceiver: in.CmdTransceiver,
		CmdONUConfig:   in.CmdONUConfig,
		CmdExit:        or(in.CmdExit, DefaultCmdExit),
		CmdDeleteONU:   or(in.CmdDeleteONU, DefaultCmdDeleteONU),
		CmdClock:       strings.TrimSpace(in.CmdClock),
	}
	if !strings.Contains(cfg.CmdInterface, "{fs}") {
		return Driver{}, fmt.Errorf("command interface C-Data wajib memakai {fs}, contoh: %s", DefaultCmdInterface)
	}
	if !hasAny(cfg.CmdDeleteONU, "{pon}", "{p}") || !hasAny(cfg.CmdDeleteONU, "{id}", "{onu}", "{ont_id}") {
		return Driver{}, fmt.Errorf("command hapus ONU C-Data wajib memakai {pon} dan {id}, contoh: %s", DefaultCmdDeleteONU)
	}
	if cfg.CmdTransceiver != "" {
		if !strings.Contains(cfg.CmdTransceiver, "{pon}") && !strings.Contains(cfg.CmdTransceiver, "{p}") {
			return Driver{}, fmt.Errorf("command transceiver C-Data wajib memakai {pon}, contoh: %s", DefaultCmdTransceiver)
		}
	}
	if cfg.CmdONUConfig != "" {
		if !strings.Contains(cfg.CmdONUConfig, "{pon}") && !strings.Contains(cfg.CmdONUConfig, "{p}") {
			return Driver{}, fmt.Errorf("command ONU config C-Data wajib memakai {pon}, contoh: %s", DefaultCmdONUConfig)
		}
	}
	compile := func(name, expr, fallback string) (*regexp.Regexp, error) {
		re, err := regexp.Compile(or(expr, fallback))
		if err != nil {
			return nil, fmt.Errorf("regex %s tidak valid: %w", name, err)
		}
		return re, nil
	}
	var err error
	if cfg.HeaderRe, err = compile("header", in.HeaderRe, DefaultHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.RowRe, err = compile("baris", in.RowRe, DefaultRowRe); err != nil {
		return Driver{}, err
	}
	for _, g := range requiredGroups {
		if cfg.RowRe.SubexpIndex(g) < 0 {
			return Driver{}, fmt.Errorf("regex baris C-Data wajib punya grup bernama (?P<%s>...)", g)
		}
	}
	if cfg.TransceiverHeaderRe, err = compile("header transceiver", in.TransceiverHeaderRe, DefaultTransceiverHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.TransceiverRowRe, err = compile("baris transceiver", in.TransceiverRowRe, DefaultTransceiverRowRe); err != nil {
		return Driver{}, err
	}
	if cfg.TransceiverRowRe.SubexpIndex("id") < 0 {
		return Driver{}, fmt.Errorf("regex baris transceiver C-Data wajib punya grup bernama (?P<id>...)")
	}
	if in.PPPoEUsernameRe != "" || cfg.CmdONUConfig != "" {
		if cfg.PPPoEUsernameRe, err = compile("pppoe_username_re", in.PPPoEUsernameRe, DefaultPPPoEUsernameRe); err != nil {
			return Driver{}, err
		}
		if cfg.PPPoEUsernameRe.NumSubexp() < 1 {
			return Driver{}, fmt.Errorf("regex PPPoE username C-Data wajib punya minimal satu grup tangkap ()")
		}
	}
	if in.CLIErrorRe != "" || cfg.CmdONUConfig != "" {
		if cfg.CLIErrorRe, err = compile("cli_error_re", in.CLIErrorRe, DefaultCLIErrorRe); err != nil {
			return Driver{}, err
		}
	}
	return Driver{Config: cfg}, nil
}

func hasAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

var defaultCLIErrorRe = regexp.MustCompile(DefaultCLIErrorRe)

func or(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func Default() Driver {
	d, err := NewDriver(Input{
		NeedEnable:     true,
		CmdTransceiver: DefaultCmdTransceiver,
		CmdClock:       DefaultCmdClock,
	})
	if err != nil {
		panic(err)
	}
	return d
}

var _ olt.DetailFetcher = Driver{}

func (d Driver) FetchONUs(ctx context.Context, t olt.Target) ([]olt.ONU, error) {
	s, cfg, onus, err := d.status(ctx, t)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if cfg.CmdTransceiver != "" || cfg.CmdONUConfig != "" {
		// Status matters more than optical readings / WAN configs:
		// a partial failure is logged while the ONU list is still returned.
		if err := readTransceiversAndConfigs(s, cfg, onus, nil); err != nil {
			log.Printf("cdata %s: data transceiver/wan dilewati sebagian: %v", t.Addr, err)
		}
	}
	return onus, nil
}

// FetchStatus reads the ONT table and the clock; FetchDetails reads the rest.
func (d Driver) FetchStatus(ctx context.Context, t olt.Target) (olt.Snapshot, error) {
	s, cfg, onus, err := d.status(ctx, t)
	if err != nil {
		return olt.Snapshot{}, err
	}
	defer s.Close()
	snap := olt.Snapshot{ONUs: onus}
	// Read after the table, so a failure here cannot cost ONU monitoring.
	if cfg.CmdClock != "" {
		if out, err := s.Run(cfg.CmdClock); err != nil {
			log.Printf("cdata %s: jam OLT dilewati: %v", t.Addr, err)
		} else if clock, err := parseClock(out); err != nil {
			log.Printf("cdata %s: jam OLT dilewati: %v", t.Addr, err)
		} else {
			snap.DeviceClock = &clock
		}
	}
	return snap, nil
}

// FetchDetails reads optical readings for all of req.ONUs and WAN config for
// those in req.ReadConfig (all of a PON's, when the command reads per PON).
func (d Driver) FetchDetails(ctx context.Context, t olt.Target, req olt.DetailRequest) error {
	cfg := d.config()
	if cfg.CmdTransceiver == "" && cfg.CmdONUConfig == "" {
		return nil
	}
	s, err := d.open(ctx, t, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	which := make(map[int]bool, len(req.ReadConfig))
	for _, i := range req.ReadConfig {
		which[i] = true
	}
	return readTransceiversAndConfigs(s, cfg, req.ONUs, which)
}

func (d Driver) config() Config {
	if d.Config.RowRe == nil {
		return Default().Config
	}
	return d.Config
}

func (d Driver) open(ctx context.Context, t olt.Target, cfg Config) (*telnet.Session, error) {
	s, err := telnet.Dial(ctx, t.Addr)
	if err != nil {
		return nil, err
	}
	if err := s.Login(t.Username, t.Password); err != nil {
		s.Close()
		return nil, err
	}
	if cfg.NeedEnable {
		if err := s.Enable(t.Password); err != nil {
			s.Close()
			return nil, err
		}
	}
	return s, nil
}

// status logs in and reads the ONT table, leaving the session open.
func (d Driver) status(ctx context.Context, t olt.Target) (*telnet.Session, Config, []olt.ONU, error) {
	cfg := d.config()
	s, err := d.open(ctx, t, cfg)
	if err != nil {
		return nil, cfg, nil, err
	}
	out, err := s.Run(cfg.CmdONUs)
	if err != nil {
		s.Close()
		return nil, cfg, nil, err
	}
	onus, err := parse(out, cfg)
	if err != nil {
		s.Close()
		return nil, cfg, nil, err
	}
	return s, cfg, onus, nil
}

// parse reads the ONT table. An output without the header is an error, not an
// empty list, so a rejected command cannot wipe the stored snapshot.
func parse(out string, cfg Config) ([]olt.ONU, error) {
	group := func(m []string, name string) string {
		if i := cfg.RowRe.SubexpIndex(name); i >= 0 && i < len(m) {
			return strings.TrimSpace(m[i])
		}
		return ""
	}
	var onus []olt.ONU
	found := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if !found {
			found = cfg.HeaderRe.MatchString(line)
			continue
		}
		m := cfg.RowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, err := strconv.Atoi(group(m, "id"))
		if err != nil {
			return nil, fmt.Errorf("ONT ID tidak valid di baris %q", line)
		}
		pon := group(m, "pon")
		if fs := group(m, "fs"); fs != "" {
			pon = fs + "/" + pon
		}
		state := group(m, "state")
		onus = append(onus, olt.ONU{
			PONPort:        pon,
			ONUID:          id,
			Serial:         group(m, "sn"),
			Description:    cleanCell(group(m, "desc")),
			Status:         status(state),
			RawState:       state,
			LastDownReason: cleanCell(group(m, "reason")),
		})
	}
	if !found {
		return nil, fmt.Errorf("output %q tidak berisi tabel ONT yang dikenali: %q", cfg.CmdONUs, snippet(out))
	}
	return onus, nil
}

func status(state string) olt.Status {
	switch strings.ToLower(state) {
	case "online":
		return olt.StatusOnline
	case "offline":
		return olt.StatusOffline
	default:
		return olt.StatusUnknown
	}
}

// cleanCell turns the device's "--" placeholders into empty values.
func cleanCell(s string) string {
	if strings.Trim(s, "- ") == "" {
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
