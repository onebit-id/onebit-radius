package cdata

import (
	"os"
	"testing"

	"radius/backend/internal/olt"
)

func TestParseONTInfoAll(t *testing.T) {
	out, err := os.ReadFile("testdata/ont_info_all.txt")
	if err != nil {
		t.Fatal(err)
	}
	onus, err := parse(string(out), Default().Config)
	if err != nil {
		t.Fatal(err)
	}
	if len(onus) != 10 {
		t.Fatalf("got %d ONUs, want 10", len(onus))
	}
	first := onus[0]
	if first.PONPort != "0/2/1" || first.ONUID != 1 || first.Serial != "CDTC5071C6E5" ||
		first.Status != olt.StatusOnline || first.LastDownReason != "dying-gasp" ||
		first.Description != "200000000016@broadband" {
		t.Errorf("first = %+v", first)
	}
	second := onus[1]
	if second.Status != olt.StatusOffline || second.LastDownReason != "LOS" || second.Description != "200000000013" {
		t.Errorf("second = %+v", second)
	}
	if second.NoHistory() {
		t.Error("offline ONU with a down cause must not count as never-seen")
	}
	empty := onus[6]
	if empty.ONUID != 10 || empty.Description != "" || empty.LastDownReason != "dying-gasp" {
		t.Errorf("onu 10 = %+v", empty)
	}
	last := onus[9]
	if last.ONUID != 15 || last.LastDownReason != "" || !last.NoHistory() {
		t.Errorf("onu 15 = %+v (NoHistory=%v)", last, last.NoHistory())
	}
}

func TestParseRejectsUnknownOutput(t *testing.T) {
	if _, err := parse("% Unknown command.", Default().Config); err == nil {
		t.Fatal("expected error")
	}
}

func TestNewDriverNeedsNamedGroups(t *testing.T) {
	if _, err := NewDriver(Input{RowRe: `^(\d+)\s+(\S+)$`}); err == nil {
		t.Fatal("expected error for regex without named groups")
	}
}
