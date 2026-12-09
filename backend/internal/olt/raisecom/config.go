package raisecom

import (
	"fmt"
	"regexp"
)

type TemplateInput struct {
	NeedEnable          bool
	CmdOnline           string
	CmdCreation         string
	CmdDescription      string
	CmdTransceiver      string
	CmdONUConfig        string
	CmdIllegalONU       string
	CmdClock            string
	CmdConfig           string
	CmdInterface        string
	CmdDeleteONU        string
	CmdExit             string
	CmdEnd              string
	OnlineHeaderRe      string
	OnlineRowRe         string
	CreationHeaderRe    string
	CreationRowRe       string
	DescriptionHeaderRe string
	DescriptionRowRe    string
	TransceiverHeaderRe string
	TransceiverRowRe    string
	PPPoEUsernameRe     string
	CLIErrorRe          string
	CLIInfoRe           string
}

type Config struct {
	NeedEnable          bool
	CmdOnline           string
	CmdCreation         string
	CmdDescription      string
	CmdTransceiver      string
	CmdONUConfig        string
	CmdIllegalONU       string
	CmdClock            string
	CmdConfig           string
	CmdInterface        string
	CmdDeleteONU        string
	CmdExit             string
	CmdEnd              string
	OnlineHeaderRe      *regexp.Regexp
	OnlineRowRe         *regexp.Regexp
	CreationHeaderRe    *regexp.Regexp
	CreationRowRe       *regexp.Regexp
	DescriptionHeaderRe *regexp.Regexp
	DescriptionRowRe    *regexp.Regexp
	TransceiverHeaderRe *regexp.Regexp
	TransceiverRowRe    *regexp.Regexp
	PPPoEUsernameRe     *regexp.Regexp
	CLIErrorRe          *regexp.Regexp
	CLIInfoRe           *regexp.Regexp
}

func DefaultConfig() Config {
	return Config{
		NeedEnable:          true,
		CmdOnline:           cmdOnline,
		CmdCreation:         cmdCreation,
		CmdDescription:      cmdDescription,
		CmdTransceiver:      cmdTransceiver,
		CmdConfig:           "config",
		CmdInterface:        "interface gpon-olt {port}",
		CmdDeleteONU:        "no create gpon-onu {onu_id}",
		CmdExit:             "exit",
		CmdEnd:              "end",
		OnlineHeaderRe:      onlineHeaderRe,
		OnlineRowRe:         onlineRowRe,
		CreationHeaderRe:    creationHeaderRe,
		CreationRowRe:       creationRowRe,
		DescriptionHeaderRe: descriptionHeaderRe,
		DescriptionRowRe:    descriptionRowRe,
		TransceiverHeaderRe: transceiverHeaderRe,
		TransceiverRowRe:    transceiverRowRe,
		PPPoEUsernameRe:     pppoeUsernameRe,
		CLIErrorRe:          cliErrorRe,
		CLIInfoRe:           cliInfoRe,
	}
}

func NewDriver(in TemplateInput) (Driver, error) {
	cfg := DefaultConfig()
	cfg.NeedEnable = in.NeedEnable
	if in.CmdOnline != "" {
		cfg.CmdOnline = in.CmdOnline
	}
	if in.CmdCreation != "" {
		cfg.CmdCreation = in.CmdCreation
	}
	cfg.CmdDescription = in.CmdDescription
	cfg.CmdTransceiver = in.CmdTransceiver
	cfg.CmdONUConfig = in.CmdONUConfig
	cfg.CmdIllegalONU = in.CmdIllegalONU
	cfg.CmdClock = in.CmdClock
	if in.CmdConfig != "" {
		cfg.CmdConfig = in.CmdConfig
	}
	if in.CmdInterface != "" {
		cfg.CmdInterface = in.CmdInterface
	}
	if in.CmdDeleteONU != "" {
		cfg.CmdDeleteONU = in.CmdDeleteONU
	}
	if in.CmdExit != "" {
		cfg.CmdExit = in.CmdExit
	}
	if in.CmdEnd != "" {
		cfg.CmdEnd = in.CmdEnd
	}

	compile := func(name, expr string, fallback *regexp.Regexp) (*regexp.Regexp, error) {
		if expr == "" {
			return fallback, nil
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("regex %s tidak valid: %w", name, err)
		}
		return re, nil
	}

	var err error
	if cfg.OnlineHeaderRe, err = compile("online_header_re", in.OnlineHeaderRe, onlineHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.OnlineRowRe, err = compile("online_row_re", in.OnlineRowRe, onlineRowRe); err != nil {
		return Driver{}, err
	}
	if cfg.CreationHeaderRe, err = compile("creation_header_re", in.CreationHeaderRe, creationHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.CreationRowRe, err = compile("creation_row_re", in.CreationRowRe, creationRowRe); err != nil {
		return Driver{}, err
	}
	if cfg.DescriptionHeaderRe, err = compile("description_header_re", in.DescriptionHeaderRe, descriptionHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.DescriptionRowRe, err = compile("description_row_re", in.DescriptionRowRe, descriptionRowRe); err != nil {
		return Driver{}, err
	}
	if cfg.TransceiverHeaderRe, err = compile("transceiver_header_re", in.TransceiverHeaderRe, transceiverHeaderRe); err != nil {
		return Driver{}, err
	}
	if cfg.TransceiverRowRe, err = compile("transceiver_row_re", in.TransceiverRowRe, transceiverRowRe); err != nil {
		return Driver{}, err
	}
	if cfg.PPPoEUsernameRe, err = compile("pppoe_username_re", in.PPPoEUsernameRe, pppoeUsernameRe); err != nil {
		return Driver{}, err
	}
	if cfg.PPPoEUsernameRe.NumSubexp() < 1 {
		return Driver{}, fmt.Errorf("regex pppoe_username_re harus punya satu grup tangkapan untuk username")
	}
	if cfg.CLIErrorRe, err = compile("cli_error_re", in.CLIErrorRe, cliErrorRe); err != nil {
		return Driver{}, err
	}
	if cfg.CLIInfoRe, err = compile("cli_info_re", in.CLIInfoRe, cliInfoRe); err != nil {
		return Driver{}, err
	}
	return Driver{Config: &cfg}, nil
}

func (d Driver) cfg() Config {
	if d.Config != nil {
		return *d.Config
	}
	return DefaultConfig()
}
