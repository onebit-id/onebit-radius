package raisecom

import (
	"reflect"
	"testing"

	"radius/backend/internal/olt"
)

func TestParseIllegalONUs(t *testing.T) {
	got, err := parseIllegalONUs(fixture(t, "illegal_onu.txt"), DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	want := []olt.IllegalONU{
		{PONPort: "2/0/15", Serial: "RCMG3AC00FF3", RegisteredAt: "2026-11-18 14:30:58"},
		{PONPort: "7/0/12", Serial: "RCMG19D8478E", RegisteredAt: "2026-11-18 14:30:24"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseIllegalONUsWithLOID(t *testing.T) {
	out := " Interface           Register                 SN                  Password    LOID        CheckCode\n" +
		" gpon-olt-1/0/1      --                       HWTC12345678        pw1         loid-77     --\n"
	got, err := parseIllegalONUs(out, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].LOID != "loid-77" || got[0].RegisteredAt != "" || got[0].PONPort != "1/0/1" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseIllegalONUsEmpty(t *testing.T) {
	header := " Interface           Register                 SN                  Password    LOID    CheckCode\n----------\n"
	for name, out := range map[string]string{"empty table": header, "no output": "", "notice": "No illegal ONU found.\n"} {
		got, err := parseIllegalONUs(out, DefaultConfig())
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: got %v, %v; want empty list", name, got, err)
		}
	}
}

func TestParseIllegalONUsRejected(t *testing.T) {
	if _, err := parseIllegalONUs("% Unknown command.\n", DefaultConfig()); err == nil {
		t.Fatal("a rejected command must fail so the stored list is kept")
	}
}
