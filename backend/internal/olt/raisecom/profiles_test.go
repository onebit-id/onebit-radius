package raisecom

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"radius/backend/internal/olt"
)

func TestParseProfiles(t *testing.T) {
	data, err := os.ReadFile("testdata/running_config_profiles.txt")
	if err != nil {
		t.Fatal(err)
	}
	list, err := parseProfiles(strings.ReplaceAll(string(data), "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	type key struct {
		kind string
		id   int
	}
	got := map[key]olt.Profile{}
	for _, p := range list {
		got[key{p.Kind, p.ID}] = p
	}
	if len(list) != 5 {
		t.Fatalf("5 profil, dapat %d: %+v", len(list), list)
	}
	l := got[key{olt.ProfileLine, 245}]
	if l.Name != "ACS-CONTOH" || !reflect.DeepEqual(l.VLANs, []int{24, 50}) || !strings.HasPrefix(l.Config, "gpon-onu-line-profile 245\nname ACS-CONTOH") {
		t.Fatalf("line 245: %+v", l)
	}
	s := got[key{olt.ProfileService, 23}]
	if s.PPPoEIPHost() != 1 || s.IPHosts[0].VLAN != 23 || !s.IPHosts[0].Route || s.IPHosts[0].Service != "Internet" || s.TR069 {
		t.Fatalf("service 23: %+v", s)
	}
	if b := got[key{olt.ProfileService, 60}]; b.PPPoEIPHost() != 0 || b.IPHosts[0].Mode != "dhcp" || b.IPHosts[0].Route {
		t.Fatalf("service 60 (bridge): %+v", b)
	}
	acs := got[key{olt.ProfileService, 247}]
	if !acs.TR069 || acs.PPPoEIPHost() != 0 || acs.IPHosts[0].Index != 2 || acs.IPHosts[0].Service != "management" {
		t.Fatalf("service 247: %+v", acs)
	}
	for _, p := range list {
		if strings.Contains(p.Config, "password") || strings.Contains(p.Config, "create gpon-onu") {
			t.Fatalf("blok profil kemasukan baris lain: %q", p.Config)
		}
	}
}

func TestParseProfilesRefusesOutputWithoutProfiles(t *testing.T) {
	if _, err := parseProfiles("% Unknown command.\n"); err == nil {
		t.Fatal("output tanpa profil harus error, agar daftar tersimpan tidak dikosongkan")
	}
}
