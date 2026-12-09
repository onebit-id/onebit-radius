package raisecom

import (
	"os"
	"regexp"
	"testing"
)

func TestParseONUConfigsSingle(t *testing.T) {
	out := "!\ngpon-onu 1/0/6/12\n iphost 1 pppoe username 20000000008@contohnet.id password secret123\n"
	got := parseONUConfigs(out, "1/0/6/12", pppoeUsernameRe)
	if got["1/0/6/12"] != "20000000008@contohnet.id" {
		t.Fatalf("username = %q", got["1/0/6/12"])
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1: %v", len(got), got)
	}
}

func TestParseONUConfigsMultipleBlocks(t *testing.T) {
	out := `!
gpon-onu 1/0/6/12
 iphost 1 pppoe username alice@isp.id password a
!
gpon-onu 1/0/6/13
 iphost 1 mode dhcp
!
gpon-onu 1/0/6/14
 iphost 1 pppoe username bob@isp.id password b
 iphost 2 pppoe username second@isp.id password c
`
	got := parseONUConfigs(out, "", pppoeUsernameRe)
	want := map[string]string{"1/0/6/12": "alice@isp.id", "1/0/6/13": "", "1/0/6/14": "bob@isp.id"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseONUConfigsWithoutHeader(t *testing.T) {
	got := parseONUConfigs(" iphost 1 pppoe username x@y password z\n", "1/0/1/1", pppoeUsernameRe)
	if got["1/0/1/1"] != "x@y" {
		t.Fatalf("got %v", got)
	}
}

func TestNewDriverPPPoERegexNeedsGroup(t *testing.T) {
	if _, err := NewDriver(TemplateInput{PPPoEUsernameRe: `pppoe username \S+`}); err == nil {
		t.Fatal("expected error for regex without capture group")
	}
	d, err := NewDriver(TemplateInput{CmdONUConfig: "show gpon-onu {onu} config", PPPoEUsernameRe: `user=(\S+)`})
	if err != nil {
		t.Fatal(err)
	}
	if d.Config.CmdONUConfig == "" || d.Config.PPPoEUsernameRe.String() != regexp.MustCompile(`user=(\S+)`).String() {
		t.Fatalf("config not applied: %+v", d.Config)
	}
}

func TestParseONUConfigsBulk6800(t *testing.T) {
	out, err := os.ReadFile("testdata/onu_config.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := parseONUConfigs(string(out), "", pppoeUsernameRe)
	want := map[string]string{
		"1/0/1/1":  "200000001@contohnet.id",
		"1/0/1/6":  "200000002@contohnet.id",
		"1/0/1/9":  "2000000003@contohnet.id",
		"1/0/1/16": "2000000004@contohnet.id",
		"1/0/1/18": "20000000005@contohnet.id",
		"1/0/1/20": "200000006@contohnet.id",
		"1/0/1/34": "2000000007@contohnet.id",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}
