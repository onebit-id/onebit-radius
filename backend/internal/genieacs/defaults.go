package genieacs

import (
	"context"
	"errors"
)

// The GenieACS web UI creates these on first start; its UI is not exposed
// here, so Smart FTTx installs them instead. Without the inform provision
// devices have no connection request credentials and tasks wait for their
// next periodic inform (often a day).

const bootstrapScript = `// Lupakan data model lama saat perangkat bootstrap (baru/di-reset) agar dibaca ulang.
const now = Date.now();
clear("Device", now);
clear("InternetGatewayDevice", now);
`

const defaultScript = `// Baca ulang parameter yang ditampilkan Smart FTTx setiap jam.
const hourly = Date.now(3600000);
const p = {path: hourly, value: hourly};

// TR-098 (InternetGatewayDevice)
declare("InternetGatewayDevice.DeviceInfo.HardwareVersion", p);
declare("InternetGatewayDevice.DeviceInfo.SoftwareVersion", p);
declare("InternetGatewayDevice.DeviceInfo.UpTime", p);
declare("InternetGatewayDevice.WANDevice.*.WANConnectionDevice.*.WANPPPConnection.*.Username", p);
declare("InternetGatewayDevice.WANDevice.*.WANConnectionDevice.*.WANPPPConnection.*.ConnectionStatus", p);
declare("InternetGatewayDevice.WANDevice.*.WANConnectionDevice.*.WANPPPConnection.*.ExternalIPAddress", p);
declare("InternetGatewayDevice.WANDevice.*.WANConnectionDevice.*.WANIPConnection.*.ExternalIPAddress", p);
declare("InternetGatewayDevice.LANDevice.*.WLANConfiguration.*.SSID", p);
declare("InternetGatewayDevice.LANDevice.*.WLANConfiguration.*.Enable", p);
declare("InternetGatewayDevice.LANDevice.*.WLANConfiguration.*.Channel", p);
declare("InternetGatewayDevice.LANDevice.*.WLANConfiguration.*.TotalAssociations", p);
declare("InternetGatewayDevice.LANDevice.*.WLANConfiguration.*.Standard", p);

// Redaman optik tiap 15 menit. Path berbeda per vendor; path yang tidak ada
// di perangkat dilewati tanpa fault.
const quarter = Date.now(900000);
const q = {path: hourly, value: quarter};
for (const base of [
  "InternetGatewayDevice.DeviceInfo.XponInterface",
  "InternetGatewayDevice.WANDevice.1.X_GponInterafceConfig",
  "InternetGatewayDevice.WANDevice.1.X_ZTE-COM_WANPONInterfaceConfig",
  "InternetGatewayDevice.WANDevice.1.X_CT-COM_GponInterfaceConfig",
  "InternetGatewayDevice.WANDevice.1.X_CT-COM_EponInterfaceConfig",
]) {
  for (const leaf of ["RXPower", "TXPower", "TransceiverTemperature", "Temperature"]) declare(base + "." + leaf, q);
}

// TR-181 (Device)
declare("Device.DeviceInfo.HardwareVersion", p);
declare("Device.DeviceInfo.SoftwareVersion", p);
declare("Device.DeviceInfo.UpTime", p);
declare("Device.PPP.Interface.*.Username", p);
declare("Device.PPP.Interface.*.ConnectionStatus", p);
declare("Device.IP.Interface.*.IPv4Address.*.IPAddress", p);
declare("Device.WiFi.SSID.*.SSID", p);
declare("Device.WiFi.SSID.*.Enable", p);
declare("Device.WiFi.AccessPoint.*.AssociatedDeviceNumberOfEntries", p);
declare("Device.Optical.Interface.*.OpticalSignalLevel", q);
declare("Device.Optical.Interface.*.TransmitOpticalLevel", q);
`

const informScript = `// Kredensial connection request, agar perintah dari Smart FTTx (reboot, ubah
// WiFi, dll.) langsung dijalankan tanpa menunggu inform berikutnya.
// Username = ID perangkat. Math.random() di provision GenieACS di-seed dengan
// ID perangkat, jadi password tetap sama untuk perangkat yang sama.
const username = declare("DeviceID.ID", {value: 1}).value[0];
const password = Math.trunc(Math.random() * Number.MAX_SAFE_INTEGER).toString(36);

// Inform berkala tiap 2 menit; status online dan antrean task di balik NAT bergantung pada ini.
const informInterval = 120;
const daily = Date.now(86400000);

for (const root of ["InternetGatewayDevice", "Device"]) {
  declare(root + ".ManagementServer.ConnectionRequestUsername", {value: daily}, {value: username});
  declare(root + ".ManagementServer.ConnectionRequestPassword", {value: daily}, {value: password});
  declare(root + ".ManagementServer.PeriodicInformEnable", {value: daily}, {value: true});
  declare(root + ".ManagementServer.PeriodicInformInterval", {value: daily}, {value: informInterval});
}
`

type defaultItem struct {
	name   string
	script string
	preset map[string]any
}

var defaults = []defaultItem{
	{"bootstrap", bootstrapScript, map[string]any{
		"weight": 0, "channel": "bootstrap", "precondition": "",
		"events":         map[string]any{"0 BOOTSTRAP": true},
		"configurations": []any{map[string]any{"type": "provision", "name": "bootstrap", "args": nil}},
	}},
	{"default", defaultScript, map[string]any{
		"weight": 0, "channel": "default", "precondition": "", "events": map[string]any{},
		"configurations": []any{map[string]any{"type": "provision", "name": "default", "args": nil}},
	}},
	{"inform", informScript, map[string]any{
		"weight": 0, "channel": "inform", "precondition": "", "events": map[string]any{},
		"configurations": []any{map[string]any{"type": "provision", "name": "inform", "args": nil}},
	}},
}

// InstallDefaults creates the bootstrap, default and inform provisions and
// presets that do not exist yet; existing ones are left as they are. It
// returns what it created, e.g. "provision inform".
func (c *Client) InstallDefaults(ctx context.Context) ([]string, error) {
	created := []string{}
	exists := func(collection, name string) (bool, error) {
		n, err := c.Count(ctx, collection, map[string]any{"_id": name})
		return n > 0, err
	}
	for _, d := range defaults {
		ok, err := exists("provisions", d.name)
		if err != nil {
			return created, err
		}
		if !ok {
			if err := c.PutScript(ctx, "provisions", d.name, d.script); err != nil {
				return created, err
			}
			created = append(created, "provision "+d.name)
		}
		ok, err = exists("presets", d.name)
		if err != nil {
			return created, err
		}
		if !ok {
			if err := c.PutPreset(ctx, d.name, d.preset); err != nil {
				return created, err
			}
			created = append(created, "preset "+d.name)
		}
	}
	return created, nil
}

// MissingDefaults lists the default provisions and presets not installed.
func (c *Client) MissingDefaults(ctx context.Context) ([]string, error) {
	var missing []string
	for _, d := range defaults {
		for _, col := range []string{"provisions", "presets"} {
			n, err := c.Count(ctx, col, map[string]any{"_id": d.name})
			if err != nil {
				return nil, err
			}
			if n == 0 {
				missing = append(missing, col[:len(col)-1]+" "+d.name)
			}
		}
	}
	return missing, nil
}

// IsUnavailable reports whether err means the ACS could not be reached.
func IsUnavailable(err error) bool {
	var u *Unavailable
	return errors.As(err, &u)
}
