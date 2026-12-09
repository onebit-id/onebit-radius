package httpapi

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestFormatBandwidth(t *testing.T) {
	cases := map[string]string{
		"20M/20M":           "20 Mbps",
		"10M/30M 40M/60M":   "30 Mbps",
		"512k/1M":           "1 Mbps",
		"512k/768k":         "768 Kbps",
		"":                  "PAKET-X",
		"garbage":           "PAKET-X",
		"15000000/15000000": "15 Mbps",
	}
	for in, want := range cases {
		if got := formatBandwidth(in, "PAKET-X"); got != want {
			t.Errorf("formatBandwidth(%q) = %q, want %q", in, got, want)
		}
	}
}

var testIsp = IspSettings{
	IspName: "PT Contoh ISP", RecapTitle: "REKAP TEST", Place: "Jakarta",
	BhpUsoRate: 1.75, DefaultIspShare: 49, SignerName: "Signer ISP", SignerTitle: "Finance",
}

func TestMergeRekapSettingsIgnoresResellerControlledShare(t *testing.T) {
	// Stale/tampered JSON written by an older version must not override ISP values.
	raw := []byte(`{"resellerName":"ContohNet","ispShare":5,"ispName":"HACK","bhpUsoRate":0}`)
	s := mergeRekapSettings(testIsp, "tenant-a", raw, nil)
	if s.IspShare != 49 || s.IspName != "PT Contoh ISP" || s.BhpUsoRate != 1.75 {
		t.Fatalf("ISP values overridden: %+v", s)
	}
	if s.ResellerName != "ContohNet" || s.ResellerSignerTitle != "RESELLER" {
		t.Fatalf("reseller identity not applied: %+v", s)
	}
	custom := 40.0
	if got := mergeRekapSettings(testIsp, "tenant-a", nil, &custom); got.IspShare != 40 || got.ResellerName != "tenant-a" {
		t.Fatalf("custom share / fallback name: %+v", got)
	}
}

func sampleRows() []rekapRow {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	paid := time.Date(2026, 11, 22, 10, 0, 0, 0, time.Local)
	return []rekapRow{
		{CustomerID: "CN10001", Name: "BUDI", Period: month, Amount: 150000, Received: 150000, Bandwidth: "20 Mbps", PaidAt: &paid, Status: "LUNAS"},
		{CustomerID: "CN20001", Name: "SITI", Period: month, Amount: 200000, Bandwidth: "30 Mbps", Status: "BELUM BAYAR"},
	}
}

func TestBuildRekapWorkbook(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	s := mergeRekapSettings(testIsp, "Reseller Contoh", []byte(`{"recapPrefix":"01/RKP-01/3DATA","resellerSignerName":"Signer Reseller"}`), nil)
	f, err := buildRekapWorkbook(s, RekapMonthly{Month: "2026-11"}, month, time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local), sampleRows())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const sh = "Rekap Bulanan"
	if v, _ := f.GetCellValue(sh, "B11"); v != "CN10001" {
		t.Fatalf("B11 = %q", v)
	}
	if v, _ := f.GetCellValue(sh, "A6"); v != "Nomor Rekap: 01/RKP-01/3DATA/XI/2026" {
		t.Fatalf("A6 = %q", v)
	}
	if fx, _ := f.GetCellFormula(sh, "F14"); fx != "SUM(F11:F12)" {
		t.Fatalf("F14 formula = %q", fx)
	}
	if out := os.Getenv("REKAP_OUT"); out != "" {
		if err := f.SaveAs(out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildRekapAllWorkbook(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	share := 45.5
	recaps := []resellerRecap{
		{Settings: mergeRekapSettings(testIsp, "ContohNet", nil, nil), Rows: sampleRows()},
		{Settings: mergeRekapSettings(testIsp, "Net: Jaya/Abadi [1]", nil, &share), Rows: nil},
	}
	f, err := buildRekapAllWorkbook(testIsp, RekapMonthly{Month: "2026-11"}, month, time.Now(), recaps)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) != 3 || sheets[0] != "Ringkasan" || sheets[2] != "Net- Jaya-Abadi -1-" {
		t.Fatalf("sheets = %q", sheets)
	}
	if fx, _ := f.GetCellFormula("Ringkasan", "D8"); !strings.HasPrefix(fx, "'ContohNet'!F") {
		t.Fatalf("D8 formula = %q", fx)
	}
	if fx, _ := f.GetCellFormula("Ringkasan", "G10"); fx != "SUM(G8:G9)" {
		t.Fatalf("G10 formula = %q", fx)
	}
	if out := os.Getenv("REKAP_ALL_OUT"); out != "" {
		if err := f.SaveAs(out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUniqueSheetName(t *testing.T) {
	used := map[string]bool{"ringkasan": true}
	long := strings.Repeat("A", 40)
	if got := uniqueSheetName(long, used); len(got) != 31 {
		t.Fatalf("len = %d", len(got))
	}
	if got := uniqueSheetName(long, used); got != strings.Repeat("A", 27)+" (2)" {
		t.Fatalf("dup = %q", got)
	}
	if got := uniqueSheetName("Ringkasan", used); got != "Ringkasan (2)" {
		t.Fatalf("reserved = %q", got)
	}
}
