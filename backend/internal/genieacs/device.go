package genieacs

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// OnlineWindow: a device that informed within this time counts as online.
// The default inform provision sets a 2 minute periodic inform, so missed
// informs up to 6 minutes are tolerated.
const OnlineWindow = 6 * time.Minute

// Param is one node of a device's data model, flattened.
type Param struct {
	Path      string `json:"path"`
	Object    bool   `json:"object,omitempty"`
	Value     any    `json:"value,omitempty"`
	Type      string `json:"type,omitempty"`
	Writable  *bool  `json:"writable,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
}

// WLAN is a WiFi network of a device, with the parameters that change it.
type WLAN struct {
	Path         string `json:"path"`
	SSID         string `json:"ssid"`
	Enabled      *bool  `json:"enabled"`
	Channel      string `json:"channel,omitempty"`
	Standard     string `json:"standard,omitempty"`
	SSIDPath     string `json:"ssid_path"`
	PasswordPath string `json:"password_path"`
	EnablePath   string `json:"enable_path"`
	// Clients is the number of associated stations, if the device reports it.
	Clients *int `json:"clients,omitempty"`
}

// PPPoE is a PPP WAN connection of a device.
type PPPoE struct {
	Path         string `json:"path"`
	Username     string `json:"username"`
	Status       string `json:"status,omitempty"`
	IP           string `json:"ip,omitempty"`
	UsernamePath string `json:"username_path"`
	PasswordPath string `json:"password_path"`
}

// Summary is what the device list and the device page show.
type Summary struct {
	ID              string            `json:"id"`
	Serial          string            `json:"serial"`
	Manufacturer    string            `json:"manufacturer"`
	OUI             string            `json:"oui"`
	ProductClass    string            `json:"product_class"`
	DataModel       string            `json:"data_model"` // "TR-098" or "TR-181"
	LastInform      *time.Time        `json:"last_inform"`
	LastBoot        *time.Time        `json:"last_boot"`
	Registered      *time.Time        `json:"registered"`
	Online          bool              `json:"online"`
	Tags            []string          `json:"tags"`
	SoftwareVersion string            `json:"software_version"`
	HardwareVersion string            `json:"hardware_version"`
	UptimeSeconds   *int64            `json:"uptime_seconds"`
	IP              string            `json:"ip"`
	PPPoEUsername   string            `json:"pppoe_username"`
	RxPower         string            `json:"rx_power"`
	TxPower         string            `json:"tx_power"`
	OpticTemp       string            `json:"optic_temperature"`
	ConnRequestURL  string            `json:"connection_request_url,omitempty"`
	WLANs           []WLAN            `json:"wlans"`
	PPPoE           []PPPoE           `json:"pppoe"`
	Virtual         map[string]string `json:"virtual_parameters"`
}

// ListProjection is the part of a device document Summarize reads, so the
// device list does not download whole data models (host tables can be large).
var ListProjection = []string{
	"_id", "_deviceId", "_lastInform", "_lastBoot", "_registered", "_tags",
	"InternetGatewayDevice.DeviceInfo.SoftwareVersion",
	"InternetGatewayDevice.DeviceInfo.HardwareVersion",
	"InternetGatewayDevice.DeviceInfo.UpTime",
	"InternetGatewayDevice.ManagementServer.ConnectionRequestURL",
	"InternetGatewayDevice.WANDevice",
	"InternetGatewayDevice.LANDevice.1.WLANConfiguration",
	"Device.DeviceInfo.SoftwareVersion",
	"Device.DeviceInfo.HardwareVersion",
	"Device.DeviceInfo.UpTime",
	"Device.ManagementServer.ConnectionRequestURL",
	"Device.PPP.Interface",
	"Device.IP.Interface",
	"Device.WiFi.SSID",
	"Device.WiFi.AccessPoint",
	"Device.WiFi.Radio",
	"Device.Optical.Interface",
	"VirtualParameters",
}

func init() { ListProjection = append(ListProjection, OpticPaths...) }

// SearchQuery matches devices whose serial, ID, product class, tag or PPPoE
// username contains text (case-insensitive). The NBI has no wildcard paths,
// so the usual WAN connection indexes are listed.
func SearchQuery(text string) map[string]any {
	re := map[string]any{"$regex": regexQuote(text), "$options": "i"}
	fields := []string{"_id", "_deviceId._SerialNumber", "_deviceId._ProductClass", "_deviceId._Manufacturer", "_tags",
		"VirtualParameters.pppoeUsername", "VirtualParameters.PPPoEUsername"}
	for i := 1; i <= 8; i++ {
		fields = append(fields, fmt.Sprintf("InternetGatewayDevice.WANDevice.1.WANConnectionDevice.%d.WANPPPConnection.1.Username", i))
	}
	for i := 1; i <= 4; i++ {
		fields = append(fields, fmt.Sprintf("Device.PPP.Interface.%d.Username", i))
	}
	or := make([]map[string]any, len(fields))
	for i, f := range fields {
		or[i] = map[string]any{f: re}
	}
	return map[string]any{"$or": or}
}

func regexQuote(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Summarize reads the fields shown in lists from a device document.
func Summarize(doc map[string]any, now time.Time) Summary {
	s := Summary{
		ID:      str(doc["_id"]),
		Tags:    []string{},
		WLANs:   []WLAN{},
		PPPoE:   []PPPoE{},
		Virtual: map[string]string{},
	}
	if id, ok := doc["_deviceId"].(map[string]any); ok {
		s.Serial = str(id["_SerialNumber"])
		s.Manufacturer = str(id["_Manufacturer"])
		s.OUI = str(id["_OUI"])
		s.ProductClass = str(id["_ProductClass"])
	}
	s.LastInform = timeOf(doc["_lastInform"])
	s.LastBoot = timeOf(doc["_lastBoot"])
	s.Registered = timeOf(doc["_registered"])
	s.Online = s.LastInform != nil && now.Sub(*s.LastInform) < OnlineWindow
	if tags, ok := doc["_tags"].([]any); ok {
		for _, t := range tags {
			s.Tags = append(s.Tags, str(t))
		}
	}

	root := "Device"
	s.DataModel = "TR-181"
	if _, ok := doc["InternetGatewayDevice"]; ok {
		root = "InternetGatewayDevice"
		s.DataModel = "TR-098"
	}
	s.SoftwareVersion = value(doc, root+".DeviceInfo.SoftwareVersion")
	s.HardwareVersion = value(doc, root+".DeviceInfo.HardwareVersion")
	s.ConnRequestURL = value(doc, root+".ManagementServer.ConnectionRequestURL")
	if up, err := strconv.ParseInt(value(doc, root+".DeviceInfo.UpTime"), 10, 64); err == nil {
		s.UptimeSeconds = &up
		// GenieACS only records _lastBoot on a BOOT event; a device that first
		// informed after booting has none, so derive it from when UpTime was read.
		if s.LastBoot == nil {
			if node, ok := lookup(doc, root+".DeviceInfo.UpTime"); ok {
				if read := timeOf(node["_timestamp"]); read != nil {
					boot := read.Add(-time.Duration(up) * time.Second)
					s.LastBoot = &boot
				}
			}
		}
	}
	summarizeOptic(doc, root, &s)

	if root == "InternetGatewayDevice" {
		summarizeTR098(doc, &s)
	} else {
		summarizeTR181(doc, &s)
	}

	if vp, ok := doc["VirtualParameters"].(map[string]any); ok {
		for name, node := range vp {
			if strings.HasPrefix(name, "_") {
				continue
			}
			if leaf, ok := node.(map[string]any); ok {
				s.Virtual[name] = str(leaf["_value"])
			}
		}
	}
	for name, v := range s.Virtual {
		switch strings.ToLower(name) {
		case "rxpower", "redaman", "rx_power":
			s.RxPower = v
		case "pppoeusername", "pppoe_username":
			if s.PPPoEUsername == "" {
				s.PPPoEUsername = v
			}
		}
	}
	return s
}

// OpticPaths are where CPEs report the PON transceiver, per vendor. Each
// object holds RXPower/TXPower and a temperature leaf.
var OpticPaths = []string{
	"InternetGatewayDevice.DeviceInfo.XponInterface",                    // C-DATA
	"InternetGatewayDevice.WANDevice.1.X_GponInterafceConfig",           // Huawei (sic)
	"InternetGatewayDevice.WANDevice.1.X_ZTE-COM_WANPONInterfaceConfig", // ZTE
	"InternetGatewayDevice.WANDevice.1.X_CT-COM_GponInterfaceConfig",    // China Telecom spec
	"InternetGatewayDevice.WANDevice.1.X_CT-COM_EponInterfaceConfig",
}

var opticTempLeaves = []string{"TransceiverTemperature", "Temperature"}

func summarizeOptic(doc map[string]any, root string, s *Summary) {
	if root == "Device" {
		// TR-181 reports levels as integers in 0.001 dBm.
		for _, m := range match(doc, "Device.Optical.Interface.*") {
			s.RxPower = milliDBm(value(doc, m.path+".OpticalSignalLevel"))
			s.TxPower = milliDBm(value(doc, m.path+".TransmitOpticalLevel"))
			if s.RxPower != "" {
				return
			}
		}
		return
	}
	for _, base := range OpticPaths {
		rx := value(doc, base+".RXPower")
		if rx == "" {
			continue
		}
		s.RxPower = dBm(rx)
		s.TxPower = dBm(value(doc, base+".TXPower"))
		for _, leaf := range opticTempLeaves {
			if t := strings.TrimSpace(value(doc, base+"."+leaf)); t != "" {
				if _, err := strconv.ParseFloat(t, 64); err == nil {
					t += " °C"
				}
				s.OpticTemp = t
				break
			}
		}
		return
	}
}

// dBm adds the unit to a bare number in the plausible dBm range; anything
// else (already with a unit, or a vendor-specific scale) is shown as is.
func dBm(v string) string {
	v = strings.TrimSpace(v)
	if f, err := strconv.ParseFloat(v, 64); err == nil && f >= -50 && f <= 10 {
		return v + " dBm"
	}
	return v
}

func milliDBm(v string) string {
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return ""
	}
	return strconv.FormatFloat(n/1000, 'f', 2, 64) + " dBm"
}

func summarizeTR098(doc map[string]any, s *Summary) {
	const wan = "InternetGatewayDevice.WANDevice.*.WANConnectionDevice.*."
	for _, m := range match(doc, wan+"WANPPPConnection.*") {
		p := PPPoE{
			Path:         m.path,
			Username:     value(doc, m.path+".Username"),
			Status:       value(doc, m.path+".ConnectionStatus"),
			IP:           value(doc, m.path+".ExternalIPAddress"),
			UsernamePath: m.path + ".Username",
			PasswordPath: m.path + ".Password",
		}
		s.PPPoE = append(s.PPPoE, p)
		if s.PPPoEUsername == "" && p.Username != "" {
			s.PPPoEUsername = p.Username
		}
		if s.IP == "" && p.IP != "" && p.Status != "Disconnected" {
			s.IP = p.IP
		}
	}
	if s.IP == "" {
		for _, m := range match(doc, wan+"WANIPConnection.*.ExternalIPAddress") {
			if v := str(m.node["_value"]); v != "" && v != "0.0.0.0" {
				s.IP = v
				break
			}
		}
	}
	for _, m := range match(doc, "InternetGatewayDevice.LANDevice.*.WLANConfiguration.*") {
		w := WLAN{
			Path:         m.path,
			SSID:         value(doc, m.path+".SSID"),
			Enabled:      boolOf(value(doc, m.path+".Enable")),
			Channel:      value(doc, m.path+".Channel"),
			Standard:     value(doc, m.path+".Standard"),
			SSIDPath:     m.path + ".SSID",
			PasswordPath: m.path + ".PreSharedKey.1.KeyPassphrase",
			EnablePath:   m.path + ".Enable",
		}
		// Most CPEs take the passphrase here; PreSharedKey.1 is the fallback
		// only when KeyPassphrase does not exist.
		if _, ok := lookup(doc, m.path+".KeyPassphrase"); ok {
			w.PasswordPath = m.path + ".KeyPassphrase"
		}
		if n, err := strconv.Atoi(value(doc, m.path+".TotalAssociations")); err == nil {
			w.Clients = &n
		}
		s.WLANs = append(s.WLANs, w)
	}
}

func summarizeTR181(doc map[string]any, s *Summary) {
	for _, m := range match(doc, "Device.PPP.Interface.*") {
		p := PPPoE{
			Path:         m.path,
			Username:     value(doc, m.path+".Username"),
			Status:       value(doc, m.path+".ConnectionStatus"),
			UsernamePath: m.path + ".Username",
			PasswordPath: m.path + ".Password",
		}
		s.PPPoE = append(s.PPPoE, p)
		if s.PPPoEUsername == "" && p.Username != "" {
			s.PPPoEUsername = p.Username
		}
	}
	for _, m := range match(doc, "Device.IP.Interface.*.IPv4Address.*.IPAddress") {
		v := str(m.node["_value"])
		if v == "" || strings.HasPrefix(v, "192.168.") || strings.HasPrefix(v, "127.") {
			continue
		}
		s.IP = v
		break
	}
	// SSIDs and access points share indexes on almost every CPE; the access
	// point holds the passphrase.
	for _, m := range match(doc, "Device.WiFi.SSID.*") {
		idx := m.path[strings.LastIndexByte(m.path, '.')+1:]
		ap := "Device.WiFi.AccessPoint." + idx
		w := WLAN{
			Path:         m.path,
			SSID:         value(doc, m.path+".SSID"),
			Enabled:      boolOf(value(doc, m.path+".Enable")),
			SSIDPath:     m.path + ".SSID",
			PasswordPath: ap + ".Security.KeyPassphrase",
			EnablePath:   m.path + ".Enable",
		}
		if n, err := strconv.Atoi(value(doc, ap+".AssociatedDeviceNumberOfEntries")); err == nil {
			w.Clients = &n
		}
		s.WLANs = append(s.WLANs, w)
	}
}

// Flatten lists every node of a device's data model in path order. Metadata
// (keys starting with "_") is left out.
func Flatten(doc map[string]any) []Param {
	var out []Param
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		for _, key := range sortedKeys(node) {
			if strings.HasPrefix(key, "_") {
				continue
			}
			child, ok := node[key].(map[string]any)
			if !ok {
				continue
			}
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			p := Param{Path: path, Timestamp: str(child["_timestamp"])}
			if w, ok := child["_writable"].(bool); ok {
				p.Writable = &w
			}
			if obj, _ := child["_object"].(bool); obj {
				p.Object = true
				out = append(out, p)
				walk(path, child)
				continue
			}
			if v, ok := child["_value"]; ok {
				p.Value = v
			}
			p.Type = str(child["_type"])
			out = append(out, p)
		}
	}
	walk("", doc)
	return out
}

// sortedKeys orders numeric instance keys numerically (1, 2, 10).
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, aErr := strconv.Atoi(keys[i])
		b, bErr := strconv.Atoi(keys[j])
		if aErr == nil && bErr == nil {
			return a < b
		}
		return keys[i] < keys[j]
	})
	return keys
}

type matched struct {
	path string
	node map[string]any
}

// match finds the nodes at a path where "*" stands for any instance number.
func match(doc map[string]any, pattern string) []matched {
	cur := []matched{{"", doc}}
	for _, part := range strings.Split(pattern, ".") {
		var next []matched
		for _, m := range cur {
			join := func(k string) string {
				if m.path == "" {
					return k
				}
				return m.path + "." + k
			}
			if part == "*" {
				for _, k := range sortedKeys(m.node) {
					if _, err := strconv.Atoi(k); err != nil {
						continue
					}
					if child, ok := m.node[k].(map[string]any); ok {
						next = append(next, matched{join(k), child})
					}
				}
				continue
			}
			if child, ok := m.node[part].(map[string]any); ok {
				next = append(next, matched{join(part), child})
			}
		}
		cur = next
	}
	return cur
}

func lookup(doc map[string]any, path string) (map[string]any, bool) {
	node := doc
	for _, part := range strings.Split(path, ".") {
		child, ok := node[part].(map[string]any)
		if !ok {
			return nil, false
		}
		node = child
	}
	return node, true
}

// value is the value of a parameter as text; empty if unknown.
func value(doc map[string]any, path string) string {
	node, ok := lookup(doc, path)
	if !ok {
		return ""
	}
	return str(node["_value"])
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

func boolOf(s string) *bool {
	switch strings.ToLower(s) {
	case "true", "1":
		b := true
		return &b
	case "false", "0":
		b := false
		return &b
	}
	return nil
}

func timeOf(v any) *time.Time {
	s, ok := v.(string)
	if !ok || s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	return &t
}
