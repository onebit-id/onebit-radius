package vendortpl

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"radius/backend/internal/olt/cdata"
	"radius/backend/internal/store"
)

// The seeded C-Data template must stay in step with the driver defaults.
func TestCDataMigrationMatchesDefaults(t *testing.T) {
	sql, err := os.ReadFile("../../store/migrations/022_cdata_template.sql")
	if err != nil {
		t.Fatal(err)
	}
	quoted := regexp.MustCompile(`'((?:[^']|'')*)'`).FindAllStringSubmatch(string(sql), -1)
	var values []string
	for _, q := range quoted {
		values = append(values, q[1])
	}
	want := []string{cdata.DefaultCmdONUs, cdata.DefaultHeaderRe, cdata.DefaultRowRe}
	for _, w := range want {
		found := false
		for _, v := range values {
			found = found || v == w
		}
		if !found {
			t.Errorf("migration lacks %q", w)
		}
	}
}

func TestBuild(t *testing.T) {
	if _, err := Build(store.OLTTemplate{Driver: DriverCData}); err != nil {
		t.Fatalf("cdata with defaults: %v", err)
	}
	if _, err := Build(store.OLTTemplate{Driver: "zte"}); err == nil {
		t.Fatal("unknown driver must fail")
	}
	if _, ok := mustBuild(t, store.OLTTemplate{Driver: DriverCData}).(cdata.Driver); !ok {
		t.Fatal("cdata template must build a cdata driver")
	}
}

func mustBuild(t *testing.T, tpl store.OLTTemplate) any {
	t.Helper()
	d, err := Build(tpl)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCDataTransceiverMigrationMatchesDefaults(t *testing.T) {
	sql, err := os.ReadFile("../../store/migrations/024_cdata_transceiver.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{cdata.DefaultCmdConfig, cdata.DefaultCmdInterface, cdata.DefaultCmdTransceiver,
		cdata.DefaultCmdExit, cdata.DefaultTransceiverHeaderRe, cdata.DefaultTransceiverRowRe} {
		if !strings.Contains(string(sql), "'"+w+"'") {
			t.Errorf("migration lacks %q", w)
		}
	}
	// A C-Data template still holding the Raisecom interface default is rejected.
	if _, err := Build(store.OLTTemplate{Driver: DriverCData, CmdInterface: "interface gpon-olt {port}", CmdTransceiver: cdata.DefaultCmdTransceiver}); err == nil {
		t.Error("raisecom interface command must be rejected for C-Data")
	}
}
