package genieacs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func leaf(v any) map[string]any {
	return map[string]any{"_object": false, "_value": v, "_type": "xsd:string", "_writable": true, "_timestamp": "2026-11-22T04:00:00Z"}
}

func obj(children map[string]any) map[string]any {
	children["_object"] = true
	return children
}

func tr098Doc() map[string]any {
	return map[string]any{
		"_id":         "00D0D0-F670L-ZTEGC1234567",
		"_deviceId":   map[string]any{"_Manufacturer": "ZTE", "_OUI": "00D0D0", "_ProductClass": "F670L", "_SerialNumber": "ZTEGC1234567"},
		"_lastInform": "2026-11-22T04:00:00.000Z",
		"_tags":       []any{"vip"},
		"InternetGatewayDevice": obj(map[string]any{
			"DeviceInfo": obj(map[string]any{"SoftwareVersion": leaf("V9"), "UpTime": leaf(float64(3600))}),
			"WANDevice": obj(map[string]any{"1": obj(map[string]any{"WANConnectionDevice": obj(map[string]any{
				"1": obj(map[string]any{"WANIPConnection": obj(map[string]any{"1": obj(map[string]any{"ExternalIPAddress": leaf("10.0.0.5")})})}),
				"2": obj(map[string]any{"WANPPPConnection": obj(map[string]any{"1": obj(map[string]any{
					"Username": leaf("budi@ion"), "ConnectionStatus": leaf("Connected"), "ExternalIPAddress": leaf("100.64.1.2"),
				})})}),
			})})}),
			"LANDevice": obj(map[string]any{"1": obj(map[string]any{"WLANConfiguration": obj(map[string]any{
				"10": obj(map[string]any{"SSID": leaf("Rumah-5G"), "Enable": leaf(false)}),
				"2":  obj(map[string]any{"SSID": leaf("Rumah"), "Enable": leaf(true), "KeyPassphrase": leaf(""), "TotalAssociations": leaf(float64(3))}),
			})})}),
		}),
		"VirtualParameters": obj(map[string]any{"RXPower": leaf("-21.5")}),
	}
}

func TestSummarizeTR098(t *testing.T) {
	now := time.Date(2026, 11, 22, 4, 5, 0, 0, time.UTC)
	s := Summarize(tr098Doc(), now)
	if s.Serial != "ZTEGC1234567" || s.DataModel != "TR-098" || !s.Online || s.SoftwareVersion != "V9" {
		t.Fatalf("summary: %+v", s)
	}
	if s.UptimeSeconds == nil || *s.UptimeSeconds != 3600 {
		t.Fatalf("uptime: %v", s.UptimeSeconds)
	}
	if s.PPPoEUsername != "budi@ion" || s.IP != "100.64.1.2" || s.RxPower != "-21.5" {
		t.Fatalf("pppoe/ip/rx: %q %q %q", s.PPPoEUsername, s.IP, s.RxPower)
	}
	if len(s.WLANs) != 2 || s.WLANs[0].SSID != "Rumah" || s.WLANs[1].SSID != "Rumah-5G" {
		t.Fatalf("wlans not in numeric order: %+v", s.WLANs)
	}
	w := s.WLANs[0]
	if w.PasswordPath != "InternetGatewayDevice.LANDevice.1.WLANConfiguration.2.KeyPassphrase" || *w.Enabled != true || *w.Clients != 3 {
		t.Fatalf("wlan 2: %+v", w)
	}
	if s.WLANs[1].PasswordPath != "InternetGatewayDevice.LANDevice.1.WLANConfiguration.10.PreSharedKey.1.KeyPassphrase" {
		t.Fatalf("fallback passphrase path: %s", s.WLANs[1].PasswordPath)
	}
	if s.PPPoE[0].PasswordPath != "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.2.WANPPPConnection.1.Password" {
		t.Fatalf("pppoe path: %+v", s.PPPoE[0])
	}
	if Summarize(tr098Doc(), now.Add(OnlineWindow)).Online {
		t.Fatal("must be offline after the online window")
	}
}

func TestSummarizeTR181(t *testing.T) {
	doc := map[string]any{
		"_id": "x",
		"Device": obj(map[string]any{
			"PPP": obj(map[string]any{"Interface": obj(map[string]any{"1": obj(map[string]any{"Username": leaf("ani@ion")})})}),
			"IP": obj(map[string]any{"Interface": obj(map[string]any{
				"1": obj(map[string]any{"IPv4Address": obj(map[string]any{"1": obj(map[string]any{"IPAddress": leaf("192.168.1.1")})})}),
				"2": obj(map[string]any{"IPv4Address": obj(map[string]any{"1": obj(map[string]any{"IPAddress": leaf("100.64.9.9")})})}),
			})}),
			"WiFi": obj(map[string]any{"SSID": obj(map[string]any{"1": obj(map[string]any{"SSID": leaf("Wifi")})})}),
		}),
	}
	s := Summarize(doc, time.Now())
	if s.DataModel != "TR-181" || s.PPPoEUsername != "ani@ion" || s.IP != "100.64.9.9" || s.Online {
		t.Fatalf("summary: %+v", s)
	}
	if len(s.WLANs) != 1 || s.WLANs[0].PasswordPath != "Device.WiFi.AccessPoint.1.Security.KeyPassphrase" {
		t.Fatalf("wlans: %+v", s.WLANs)
	}
}

func TestFlatten(t *testing.T) {
	params := Flatten(tr098Doc())
	var paths []string
	for _, p := range params {
		paths = append(paths, p.Path)
	}
	joined := strings.Join(paths, "\n")
	if strings.Contains(joined, "_deviceId") || strings.Contains(joined, "_lastInform") {
		t.Fatal("metadata must be left out")
	}
	i2 := strings.Index(joined, "WLANConfiguration.2\n")
	i10 := strings.Index(joined, "WLANConfiguration.10\n")
	if i2 < 0 || i10 < 0 || i2 > i10 {
		t.Fatalf("instances must be in numeric order:\n%s", joined)
	}
	for _, p := range params {
		if p.Path == "InternetGatewayDevice.DeviceInfo.SoftwareVersion" {
			if p.Object || p.Value != "V9" || p.Writable == nil || !*p.Writable {
				t.Fatalf("leaf: %+v", p)
			}
			return
		}
	}
	t.Fatal("SoftwareVersion missing")
}

func TestSearchQueryEscapesRegex(t *testing.T) {
	q := SearchQuery("a.b(c")
	data, _ := json.Marshal(q)
	if !strings.Contains(string(data), `a\\.b\\(c`) {
		t.Fatalf("regex not escaped: %s", data)
	}
}

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/devices/":
			if r.URL.Query().Get("query") != `{"_id":"a"}` || r.URL.Query().Get("limit") != "1" {
				t.Errorf("query: %s", r.URL.RawQuery)
			}
			w.Header().Set("total", "7")
			w.Write([]byte(`[{"_id":"a"}]`))
		case r.Method == http.MethodPost && r.URL.EscapedPath() == "/devices/OUI-F670L%2520V9-SN/tasks":
			if !strings.Contains(r.URL.RawQuery, "connection_request") {
				t.Errorf("no connection request: %s", r.URL.RawQuery)
			}
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			w.Write(append(body[:len(body)-1], []byte(`,"_id":"t1"}`)...))
		case r.URL.Path == "/devices/missing/tasks":
			http.Error(w, "No such device", http.StatusNotFound)
		case r.Method == http.MethodPut && r.URL.Path == "/provisions/bad":
			http.Error(w, "SyntaxError: Unexpected token", http.StatusBadRequest)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()
	// Go's server answers the reason phrase it knows; GenieACS sends its own.
	// Replace it to check that the reason is read from the status line.
	c := New(srv.URL)
	c.http.Transport = reasonTransport{http.DefaultTransport}
	ctx := context.Background()

	doc, err := c.Device(ctx, "a")
	if err != nil || doc["_id"] != "a" {
		t.Fatalf("device: %v %v", doc, err)
	}
	res, err := c.PushTask(ctx, "OUI-F670L%20V9-SN", Task{"name": "reboot"})
	if err != nil || res.Done || res.Reason != "Device is offline" || res.Task["_id"] != "t1" {
		t.Fatalf("task: %+v %v", res, err)
	}
	if _, err := c.PushTask(ctx, "missing", Task{"name": "reboot"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing device: %v", err)
	}
	var nbi *Error
	if err := c.PutScript(ctx, "provisions", "bad", "("); !errors.As(err, &nbi) || nbi.Status != 400 || !strings.Contains(nbi.Message, "SyntaxError") {
		t.Fatalf("bad script: %v", err)
	}
	if _, err := New("http://127.0.0.1:1").Version(ctx); !IsUnavailable(err) {
		t.Fatalf("unreachable: %v", err)
	}
}

type reasonTransport struct{ next http.RoundTripper }

func (t reasonTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(r)
	if err == nil && resp.StatusCode == http.StatusAccepted {
		resp.Status = "202 Device is offline"
	}
	return resp, err
}

// TestLiveNBI runs against a real GenieACS NBI when GENIEACS_TEST_NBI_URL is
// set. It creates and removes presets and provisions named test-*; use a
// throwaway ACS, never the production one.
func TestLiveNBI(t *testing.T) {
	base := os.Getenv("GENIEACS_TEST_NBI_URL")
	if base == "" {
		t.Skip("GENIEACS_TEST_NBI_URL tidak diisi")
	}
	ctx := context.Background()
	c := New(base)
	if v, err := c.Version(ctx); err != nil || v == "" {
		t.Fatalf("version: %q %v", v, err)
	}
	if _, err := c.InstallDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if missing, err := c.MissingDefaults(ctx); err != nil || len(missing) != 0 {
		t.Fatalf("missing after install: %v %v", missing, err)
	}
	if err := c.PutScript(ctx, "provisions", "test-x", "declare(\"Device.DeviceInfo.UpTime\", {value: 1});"); err != nil {
		t.Fatal(err)
	}
	var nbi *Error
	if err := c.PutScript(ctx, "provisions", "test-bad", "declare(("); !errors.As(err, &nbi) || nbi.Status != 400 {
		t.Fatalf("bad script accepted: %v", err)
	}
	if err := c.Delete(ctx, "provisions", "test-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PushTask(ctx, "no-such-device", Task{"name": "reboot"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("task on missing device: %v", err)
	}
	docs, total, err := c.List(ctx, "devices", ListOptions{Query: SearchQuery("zte"), Projection: ListProjection, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d perangkat cocok 'zte', %d di halaman ini", total, len(docs))
	for _, d := range docs {
		s := Summarize(d, time.Now())
		t.Logf("%s serial=%s pppoe=%s ip=%s", s.ID, s.Serial, s.PPPoEUsername, s.IP)
		if s.ID == "" {
			t.Fatal("summary without id")
		}
	}
}

func TestSummarizeOpticAndBoot(t *testing.T) {
	up := leaf(float64(600)) // read at 2026-11-22T04:00:00Z
	doc := map[string]any{
		"_id":         "C4CD50-FD511GD-CDTC50E4B362",
		"_lastInform": "2026-11-22T04:00:00.000Z",
		"InternetGatewayDevice": obj(map[string]any{
			"DeviceInfo": obj(map[string]any{
				"UpTime": up,
				"XponInterface": obj(map[string]any{
					"RXPower": leaf("-18.57 dBm"), "TXPower": leaf("1.98"), "TransceiverTemperature": leaf("39"),
				}),
			}),
		}),
	}
	s := Summarize(doc, time.Now())
	if s.RxPower != "-18.57 dBm" || s.TxPower != "1.98 dBm" || s.OpticTemp != "39 °C" {
		t.Fatalf("optic: %q %q %q", s.RxPower, s.TxPower, s.OpticTemp)
	}
	if s.LastBoot == nil || !s.LastBoot.Equal(time.Date(2026, 11, 22, 3, 50, 0, 0, time.UTC)) {
		t.Fatalf("boot: %v", s.LastBoot)
	}

	tr181 := map[string]any{"Device": obj(map[string]any{"Optical": obj(map[string]any{"Interface": obj(map[string]any{
		"1": obj(map[string]any{"OpticalSignalLevel": leaf(float64(-21340)), "TransmitOpticalLevel": leaf(float64(2100))}),
	})})})}
	if s := Summarize(tr181, time.Now()); s.RxPower != "-21.34 dBm" || s.TxPower != "2.10 dBm" {
		t.Fatalf("tr181 optic: %q %q", s.RxPower, s.TxPower)
	}
}
