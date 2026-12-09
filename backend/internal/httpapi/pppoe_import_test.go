package httpapi

import "testing"

func TestParsePppSecrets(t *testing.T) {
	rsc := `# nov/25/2026 by RouterOS 7.12
/ppp profile
add name=10M local-address=10.0.0.1
/ppp secret
add name=budi password=rahasia profile=10M service=pppoe
add comment="Pelanggan A" name="ani santoso" password="p@ss\"w0rd" \
    profile=10M service=pppoe
add name=l2 password=x service=l2tp
add name=nopass service=pppoe
add disabled=yes name=dedi password=123 remote-address=10.0.0.5
/ppp secret add name=inline password=abc
/ip pool
add name=pool1 ranges=10.0.0.2-10.0.0.254
`
	got, skipped := parsePppSecrets(rsc)
	want := []rscSecret{
		{"budi", "rahasia"},
		{"ani santoso", `p@ss"w0rd`},
		{"dedi", "123"},
		{"inline", "abc"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d secrets %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("secret %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(skipped) != 2 {
		t.Errorf("skipped = %+v, want 2 entries", skipped)
	}
}
