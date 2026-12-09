package whatsapp

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"081234567890":      "6281234567890",
		"+62 812-3456-7890": "6281234567890",
		"6281234567890":     "6281234567890",
		"81234567890":       "6281234567890",
	}
	for in, want := range ok {
		got, err := NormalizePhone(in)
		if err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "021555123", "12345", "0812", "+1 415 555 0100"} {
		if got, err := NormalizePhone(in); err == nil {
			t.Errorf("NormalizePhone(%q) = %q; want error", in, got)
		}
	}
}

func TestFormatRupiah(t *testing.T) {
	cases := map[float64]string{0: "Rp0", 999: "Rp999", 1000: "Rp1.000", 166500: "Rp166.500", 1234567: "Rp1.234.567"}
	for in, want := range cases {
		if got := FormatRupiah(in); got != want {
			t.Errorf("FormatRupiah(%v) = %q; want %q", in, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	msg := InvoiceMessage{
		CustomerName: "Budi", BrandName: "ContohNet", InvoiceNumber: "INV-1",
		ProfileName: "10 Mbps", Amount: 166500,
		PeriodStart: d("2026-12-01"), PeriodEnd: d("2026-12-31"), DueDate: d("2026-12-01"),
		PortalURL: "https://portal.contoh.net/invoices",
	}.Render()
	for _, want := range []string{"Halo Budi", "1 Desember 2026 s/d 31 Desember 2026", "*Rp166.500*", "https://portal.contoh.net/invoices"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q:\n%s", want, msg)
		}
	}
}
