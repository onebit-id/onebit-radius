// Package olt defines the vendor-neutral contract for reading ONU state.
package olt

import (
	"context"
	"time"
)

// DeviceTimeLayout is the format of LastLoginAt and LastDownAt.
const DeviceTimeLayout = "2006-01-02 15:04:05"

type Status string

const (
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
	StatusUnknown Status = "unknown"
)

type ONU struct {
	PONPort        string `json:"pon_port"`
	ONUID          int    `json:"onu_id"`
	Serial         string `json:"serial"`
	DeviceType     string `json:"device_type"`
	Description    string `json:"description"` // customer name, as configured on the OLT
	Status         Status `json:"status"`
	RawState       string `json:"raw_state"` // state text as reported by the device
	DistanceM      *int   `json:"distance_m"`
	LastLoginAt    string `json:"last_login_at"` // device clock, "YYYY-MM-DD HH:MM:SS" or empty
	LastDownAt     string `json:"last_down_at"`  // device clock, "YYYY-MM-DD HH:MM:SS" or empty
	LastDownReason string `json:"last_down_reason"`
	PPPoEUsername  string `json:"pppoe_username"` // from the ONU's running config
	Transceiver

	// ConfigRead is true when the ONU's config was read this poll, so an empty
	// PPPoEUsername means "none configured" rather than "not read".
	ConfigRead bool `json:"-"`

	// ConfigReadAt is when the stored config was last read, nil if never: the
	// detail poll reads the least recently read first.
	ConfigReadAt *time.Time `json:"-"`

	// TransceiverRead is true when the optical readings were read this poll,
	// so nil readings mean "none" rather than "not read".
	TransceiverRead bool `json:"-"`

	// LastDownAt read in the OLT's time zone; nil if it could not be parsed.
	ReportedDownAt *time.Time `json:"-"`
}

// Transceiver holds an ONU's optical readings. A nil field means no reading.
type Transceiver struct {
	TemperatureC *float64 `json:"temperature_c"`
	VoltageMV    *float64 `json:"voltage_mv"`
	BiasMA       *float64 `json:"bias_ma"`
	TxPowerDBm   *float64 `json:"tx_power_dbm"`
	RxPowerDBm   *float64 `json:"rx_power_dbm"`
}

// NoHistory reports an offline ONU with no login, logout or down cause on
// record (some vendors, like C-Data, report only the cause). The cause
// is unknown: it may be not yet installed, or a terminated client that was never
// removed from the OLT.
func (n ONU) NoHistory() bool {
	return n.Status == StatusOffline && n.LastLoginAt == "" && n.LastDownAt == "" && n.LastDownReason == ""
}

type Target struct {
	Addr     string // host:port
	Username string
	Password string
}

// Driver reads ONU state from one vendor's CLI. Implementations must return an
// error, not an empty list, when device output cannot be understood: a
// successful result replaces the stored snapshot.
type Driver interface {
	FetchONUs(ctx context.Context, t Target) ([]ONU, error)
}

// ONURef names one ONU to act on. Serial guards against the ID having been
// reused by a different ONU since the list was shown.
type ONURef struct {
	PONPort string `json:"pon_port"`
	ONUID   int    `json:"onu_id"`
	Serial  string `json:"serial"`
}

// DeleteOutcome is what happened to one requested ONU. An empty Error means the
// device accepted the delete command.
type DeleteOutcome struct {
	ONURef
	Error string `json:"error,omitempty"`
}

// Deleter is implemented by drivers that can remove ONUs from the device. It
// must re-read the device first and only delete ONUs that are still offline
// with the same serial; the rest are returned with an Error and left alone.
type Deleter interface {
	DeleteOfflineONUs(ctx context.Context, t Target, refs []ONURef) ([]DeleteOutcome, error)
}

// IllegalONU is an ONU the OLT sees on a PON port but that is not registered
// (created) on it.
type IllegalONU struct {
	PONPort      string `json:"pon_port"`
	Serial       string `json:"serial"`
	LOID         string `json:"loid"`
	RegisteredAt string `json:"registered_at"` // device clock, as printed; empty if none
}

// Snapshot is everything one poll read from an OLT. IllegalRead is false when
// the illegal-ONU list was not read, so the stored list must be kept as is.
type Snapshot struct {
	ONUs        []ONU
	Illegal     []IllegalONU
	IllegalRead bool

	// DeviceClock is the OLT's own clock as an absolute instant (its reported
	// time zone offset applied), for comparison with the server clock. Nil when
	// the clock was not read or could not be parsed.
	DeviceClock *time.Time
}

// SnapshotFetcher is implemented by drivers that read more than the ONU list
// in the same session.
type SnapshotFetcher interface {
	FetchSnapshot(ctx context.Context, t Target) (Snapshot, error)
}

// DetailRequest asks for the slow per-ONU details of an OLT's ONUs: optical
// readings for all of them, and config (PPPoE username) for those listed in
// ReadConfig, by index into ONUs.
type DetailRequest struct {
	ONUs       []ONU
	ReadConfig []int
}

// DetailFetcher is implemented by drivers whose transceiver and config reads
// are too slow for every status poll (minutes on an OLT with thousands of
// ONUs). The poller then reads status with FetchStatus and the details, less
// often and in a session of their own, with FetchDetails.
type DetailFetcher interface {
	// FetchStatus reads everything but optical readings and ONU config.
	FetchStatus(ctx context.Context, t Target) (Snapshot, error)
	// FetchDetails fills req.ONUs in place, setting TransceiverRead and
	// ConfigRead on what it read. On error, what was read so far is kept.
	FetchDetails(ctx context.Context, t Target, req DetailRequest) error
}

// ActivateRequest registers an unregistered (illegal) ONU on a PON port.
type ActivateRequest struct {
	PONPort string
	Serial  string
	// ONUID 0 means the lowest free ID on the port.
	ONUID          int
	LineProfile    int
	ServiceProfile int
	Description    string
	// PPPoE is set on the ONU only when the username is not empty, on IP host
	// PPPoEIPHost (1 when 0). SetPPPoEMode also sends "iphost N mode pppoe",
	// for a service profile whose IP host is not known to be PPPoE already.
	PPPoEUsername string
	PPPoEPassword string
	PPPoEIPHost   int
	SetPPPoEMode  bool
	// Save writes the running configuration to startup after activating.
	Save bool
}

// ActivateResult is what the device did. ONUID is set once the ONU was
// created, even when a later command (description, PPPoE) was refused; the
// transcript never contains the PPPoE password.
type ActivateResult struct {
	ONUID      int
	Transcript string
}

// Activator is implemented by drivers that can register ONUs. It must check
// on the device that the serial is not registered yet and the ID is free.
type Activator interface {
	ActivateONU(ctx context.Context, t Target, req ActivateRequest) (ActivateResult, error)
}

// Profile kinds.
const (
	ProfileLine    = "line"
	ProfileService = "service"
)

// IPHost is one IP host (WAN) of a service profile.
type IPHost struct {
	Index   int    `json:"index"`
	Mode    string `json:"mode,omitempty"` // pppoe, dhcp, static
	VLAN    int    `json:"vlan,omitempty"`
	Service string `json:"service,omitempty"` // Internet, management...
	Route   bool   `json:"route,omitempty"`   // service mode route (else bridge or unset)
}

// Profile is an ONU line or service profile configured on an OLT.
type Profile struct {
	Kind string `json:"kind"`
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Line profiles: the VLANs their GEM ports map.
	VLANs []int `json:"vlans"`
	// Service profiles: their IP hosts, and whether they bind a TR-069 profile.
	IPHosts []IPHost `json:"iphosts"`
	TR069   bool     `json:"tr069"`
	// Config is the profile's block in the running config, as read.
	Config string `json:"config"`
}

// PPPoEIPHost is the index of the service profile's PPPoE IP host, 0 if none.
func (p Profile) PPPoEIPHost() int {
	for _, h := range p.IPHosts {
		if h.Mode == "pppoe" {
			return h.Index
		}
	}
	return 0
}

// ProfileReader is implemented by drivers that can list the ONU profiles
// configured on the OLT. It is slow (the whole running config), so callers
// store the result instead of reading it on every poll.
type ProfileReader interface {
	ReadProfiles(ctx context.Context, t Target) ([]Profile, error)
}
