package whatsapp

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WIB is fixed UTC+7; Indonesia has no DST, so no tzdata is needed in the image.
var WIB = time.FixedZone("WIB", 7*3600)

// NormalizePhone turns Indonesian numbers in the usual shapes
// (0812..., 812..., +62 812-..., 62812...) into the 62812... form.
func NormalizePhone(raw string) (string, error) {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case strings.HasPrefix(d, "62"):
	case strings.HasPrefix(d, "0"):
		d = "62" + d[1:]
	case strings.HasPrefix(d, "8"):
		d = "62" + d
	default:
		return "", errors.New("format nomor tidak dikenali")
	}
	// 62 + 8..13 digit subscriber number.
	if len(d) < 10 || len(d) > 15 || d[2] != '8' {
		return "", errors.New("nomor HP tidak valid")
	}
	return d, nil
}

// InvoiceMessage holds everything needed to render an invoice notification.
type InvoiceMessage struct {
	CustomerName  string
	BrandName     string
	InvoiceNumber string
	ProfileName   string
	Amount        float64
	PeriodStart   time.Time
	PeriodEnd     time.Time
	DueDate       time.Time
	PortalURL     string
}

var monthsID = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli",
	"Agustus", "September", "Oktober", "November", "Desember"}

func formatDateID(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), monthsID[t.Month()], t.Year())
}

// FormatRupiah formats 150000 as "Rp150.000".
func FormatRupiah(v float64) string {
	n := int64(v + 0.5)
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-Rp" + string(out)
	}
	return "Rp" + string(out)
}

func (m InvoiceMessage) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Halo %s,\n\n", m.CustomerName)
	fmt.Fprintf(&b, "Tagihan internet *%s* periode %s s/d %s sudah terbit.\n\n",
		m.BrandName, formatDateID(m.PeriodStart), formatDateID(m.PeriodEnd))
	fmt.Fprintf(&b, "No. Invoice : %s\n", m.InvoiceNumber)
	if m.ProfileName != "" {
		fmt.Fprintf(&b, "Paket       : %s\n", m.ProfileName)
	}
	fmt.Fprintf(&b, "Total       : *%s*\n", FormatRupiah(m.Amount))
	fmt.Fprintf(&b, "Jatuh tempo : %s\n", formatDateID(m.DueDate))
	if m.PortalURL != "" {
		fmt.Fprintf(&b, "\nLihat & bayar tagihan: %s\n", m.PortalURL)
	}
	b.WriteString("\nMohon abaikan pesan ini jika sudah melakukan pembayaran. Terima kasih.\n\n")
	b.WriteString(m.BrandName)
	return b.String()
}
