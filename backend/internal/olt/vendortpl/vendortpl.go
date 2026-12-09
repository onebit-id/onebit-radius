// Package vendortpl builds an OLT driver from a stored vendor template.
package vendortpl

import (
	"fmt"

	"radius/backend/internal/olt"
	"radius/backend/internal/olt/cdata"
	"radius/backend/internal/olt/raisecom"
	"radius/backend/internal/store"
)

const (
	DriverRaisecom = "raisecom"
	DriverCData    = "cdata"
)

// Build returns the driver the template describes, or an error naming the
// field that is invalid.
func Build(tpl store.OLTTemplate) (olt.Driver, error) {
	switch tpl.Driver {
	case "", DriverRaisecom:
		return raisecom.NewDriver(raisecom.TemplateInput{
			NeedEnable:          tpl.NeedEnable,
			CmdOnline:           tpl.CmdOnline,
			CmdCreation:         tpl.CmdCreation,
			CmdDescription:      tpl.CmdDescription,
			CmdTransceiver:      tpl.CmdTransceiver,
			CmdONUConfig:        tpl.CmdONUConfig,
			CmdIllegalONU:       tpl.CmdIllegalONU,
			CmdClock:            tpl.CmdClock,
			CmdConfig:           tpl.CmdConfig,
			CmdInterface:        tpl.CmdInterface,
			CmdDeleteONU:        tpl.CmdDeleteONU,
			CmdExit:             tpl.CmdExit,
			CmdEnd:              tpl.CmdEnd,
			OnlineHeaderRe:      tpl.OnlineHeaderRe,
			OnlineRowRe:         tpl.OnlineRowRe,
			CreationHeaderRe:    tpl.CreationHeaderRe,
			CreationRowRe:       tpl.CreationRowRe,
			DescriptionHeaderRe: tpl.DescriptionHeaderRe,
			DescriptionRowRe:    tpl.DescriptionRowRe,
			TransceiverHeaderRe: tpl.TransceiverHeaderRe,
			TransceiverRowRe:    tpl.TransceiverRowRe,
			PPPoEUsernameRe:     tpl.PPPoEUsernameRe,
			CLIErrorRe:          tpl.CLIErrorRe,
			CLIInfoRe:           tpl.CLIInfoRe,
		})
	case DriverCData:
		return cdata.NewDriver(cdata.Input{
			NeedEnable:          tpl.NeedEnable,
			CmdONUs:             tpl.CmdOnline,
			HeaderRe:            tpl.OnlineHeaderRe,
			RowRe:               tpl.OnlineRowRe,
			CmdConfig:           tpl.CmdConfig,
			CmdInterface:        tpl.CmdInterface,
			CmdTransceiver:      tpl.CmdTransceiver,
			CmdONUConfig:        tpl.CmdONUConfig,
			CmdExit:             tpl.CmdExit,
			CmdDeleteONU:        tpl.CmdDeleteONU,
			CmdClock:            tpl.CmdClock,
			TransceiverHeaderRe: tpl.TransceiverHeaderRe,
			TransceiverRowRe:    tpl.TransceiverRowRe,
			PPPoEUsernameRe:     tpl.PPPoEUsernameRe,
			CLIErrorRe:          tpl.CLIErrorRe,
		})
	default:
		return nil, fmt.Errorf("driver template tidak dikenal: %q", tpl.Driver)
	}
}
