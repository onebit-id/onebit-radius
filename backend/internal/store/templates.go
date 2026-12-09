package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrBuiltinTemplate = errors.New("template bawaan tidak dapat dihapus")

type OLTTemplate struct {
	ID                  int64     `json:"id"`
	Slug                string    `json:"slug"`
	Name                string    `json:"name"`
	Driver              string    `json:"driver"`
	NeedEnable          bool      `json:"need_enable"`
	CmdOnline           string    `json:"cmd_online"`
	CmdCreation         string    `json:"cmd_creation"`
	CmdDescription      string    `json:"cmd_description"`
	CmdTransceiver      string    `json:"cmd_transceiver"`
	CmdONUConfig        string    `json:"cmd_onu_config"`
	CmdIllegalONU       string    `json:"cmd_illegal_onu"`
	CmdClock            string    `json:"cmd_clock"`
	CmdConfig           string    `json:"cmd_config"`
	CmdInterface        string    `json:"cmd_interface"`
	CmdDeleteONU        string    `json:"cmd_delete_onu"`
	CmdExit             string    `json:"cmd_exit"`
	CmdEnd              string    `json:"cmd_end"`
	OnlineHeaderRe      string    `json:"online_header_re"`
	OnlineRowRe         string    `json:"online_row_re"`
	CreationHeaderRe    string    `json:"creation_header_re"`
	CreationRowRe       string    `json:"creation_row_re"`
	DescriptionHeaderRe string    `json:"description_header_re"`
	DescriptionRowRe    string    `json:"description_row_re"`
	TransceiverHeaderRe string    `json:"transceiver_header_re"`
	TransceiverRowRe    string    `json:"transceiver_row_re"`
	PPPoEUsernameRe     string    `json:"pppoe_username_re"`
	CLIErrorRe          string    `json:"cli_error_re"`
	CLIInfoRe           string    `json:"cli_info_re"`
	IsBuiltin           bool      `json:"is_builtin"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

const templateCols = `
	id, slug, name, need_enable,
	cmd_online, cmd_creation, cmd_description, cmd_transceiver,
	cmd_config, cmd_interface, cmd_delete_onu, cmd_exit, cmd_end,
	online_header_re, online_row_re,
	creation_header_re, creation_row_re,
	description_header_re, description_row_re,
	transceiver_header_re, transceiver_row_re,
	cli_error_re, cli_info_re,
	is_builtin, created_at, updated_at,
	cmd_onu_config, pppoe_username_re, driver, cmd_illegal_onu, cmd_clock`

func scanTemplate(row pgx.CollectableRow) (OLTTemplate, error) {
	var t OLTTemplate
	err := row.Scan(
		&t.ID, &t.Slug, &t.Name, &t.NeedEnable,
		&t.CmdOnline, &t.CmdCreation, &t.CmdDescription, &t.CmdTransceiver,
		&t.CmdConfig, &t.CmdInterface, &t.CmdDeleteONU, &t.CmdExit, &t.CmdEnd,
		&t.OnlineHeaderRe, &t.OnlineRowRe,
		&t.CreationHeaderRe, &t.CreationRowRe,
		&t.DescriptionHeaderRe, &t.DescriptionRowRe,
		&t.TransceiverHeaderRe, &t.TransceiverRowRe,
		&t.CLIErrorRe, &t.CLIInfoRe,
		&t.IsBuiltin, &t.CreatedAt, &t.UpdatedAt,
		&t.CmdONUConfig, &t.PPPoEUsernameRe, &t.Driver, &t.CmdIllegalONU, &t.CmdClock,
	)
	return t, err
}

func (s *Store) ListOLTTemplates(ctx context.Context) ([]OLTTemplate, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+templateCols+` FROM olt_templates ORDER BY is_builtin DESC, name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, scanTemplate)
}

func (s *Store) GetOLTTemplateBySlug(ctx context.Context, slug string) (OLTTemplate, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+templateCols+` FROM olt_templates WHERE slug = $1`, slug)
	if err != nil {
		return OLTTemplate{}, err
	}
	defer rows.Close()
	t, err := pgx.CollectExactlyOneRow(rows, scanTemplate)
	if errors.Is(err, pgx.ErrNoRows) {
		return OLTTemplate{}, ErrNotFound
	}
	return t, err
}

func (s *Store) CreateOLTTemplate(ctx context.Context, t OLTTemplate) (OLTTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		INSERT INTO olt_templates (
			slug, name, need_enable,
			cmd_online, cmd_creation, cmd_description, cmd_transceiver,
			cmd_config, cmd_interface, cmd_delete_onu, cmd_exit, cmd_end,
			online_header_re, online_row_re,
			creation_header_re, creation_row_re,
			description_header_re, description_row_re,
			transceiver_header_re, transceiver_row_re,
			cli_error_re, cli_info_re, is_builtin,
			cmd_onu_config, pppoe_username_re, driver, cmd_illegal_onu, cmd_clock
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17, $18, $19, $20, $21, $22, false,
			$23, $24, $25, $26, $27
		) RETURNING `+templateCols,
		t.Slug, t.Name, t.NeedEnable,
		t.CmdOnline, t.CmdCreation, t.CmdDescription, t.CmdTransceiver,
		t.CmdConfig, t.CmdInterface, t.CmdDeleteONU, t.CmdExit, t.CmdEnd,
		t.OnlineHeaderRe, t.OnlineRowRe,
		t.CreationHeaderRe, t.CreationRowRe,
		t.DescriptionHeaderRe, t.DescriptionRowRe,
		t.TransceiverHeaderRe, t.TransceiverRowRe,
		t.CLIErrorRe, t.CLIInfoRe,
		t.CmdONUConfig, t.PPPoEUsernameRe, t.Driver, t.CmdIllegalONU, t.CmdClock,
	)
	if err != nil {
		return OLTTemplate{}, mapErr(err)
	}
	defer rows.Close()
	out, err := pgx.CollectExactlyOneRow(rows, scanTemplate)
	return out, mapErr(err)
}

func (s *Store) UpdateOLTTemplate(ctx context.Context, id int64, t OLTTemplate) (OLTTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE olt_templates SET
			name = $2,
			need_enable = $3,
			cmd_online = $4,
			cmd_creation = $5,
			cmd_description = $6,
			cmd_transceiver = $7,
			cmd_config = $8,
			cmd_interface = $9,
			cmd_delete_onu = $10,
			cmd_exit = $11,
			cmd_end = $12,
			online_header_re = $13,
			online_row_re = $14,
			creation_header_re = $15,
			creation_row_re = $16,
			description_header_re = $17,
			description_row_re = $18,
			transceiver_header_re = $19,
			transceiver_row_re = $20,
			cli_error_re = $21,
			cli_info_re = $22,
			cmd_onu_config = $23,
			pppoe_username_re = $24,
			driver = $25,
			cmd_illegal_onu = $26,
			cmd_clock = $27,
			updated_at = now()
		WHERE id = $1
		RETURNING `+templateCols,
		id, t.Name, t.NeedEnable,
		t.CmdOnline, t.CmdCreation, t.CmdDescription, t.CmdTransceiver,
		t.CmdConfig, t.CmdInterface, t.CmdDeleteONU, t.CmdExit, t.CmdEnd,
		t.OnlineHeaderRe, t.OnlineRowRe,
		t.CreationHeaderRe, t.CreationRowRe,
		t.DescriptionHeaderRe, t.DescriptionRowRe,
		t.TransceiverHeaderRe, t.TransceiverRowRe,
		t.CLIErrorRe, t.CLIInfoRe,
		t.CmdONUConfig, t.PPPoEUsernameRe, t.Driver, t.CmdIllegalONU, t.CmdClock,
	)
	if err != nil {
		return OLTTemplate{}, mapErr(err)
	}
	defer rows.Close()
	out, err := pgx.CollectExactlyOneRow(rows, scanTemplate)
	if errors.Is(err, pgx.ErrNoRows) {
		return OLTTemplate{}, ErrNotFound
	}
	return out, mapErr(err)
}

func (s *Store) DeleteOLTTemplate(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var slug string
		var builtin bool
		err := tx.QueryRow(ctx, `SELECT slug, is_builtin FROM olt_templates WHERE id = $1`, id).Scan(&slug, &builtin)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if builtin {
			return ErrBuiltinTemplate
		}
		var inUse int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM olts WHERE vendor = $1`, slug).Scan(&inUse); err != nil {
			return err
		}
		if inUse > 0 {
			return ErrInUse
		}
		_, err = tx.Exec(ctx, `DELETE FROM olt_templates WHERE id = $1`, id)
		return err
	})
}
