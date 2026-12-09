package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestInSendWindow(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 25, h, m, 0, 0, WIB) }
	cases := []struct {
		t    time.Time
		want bool
	}{
		{at(7, 59), false}, {at(8, 0), true}, {at(19, 59), true}, {at(20, 0), false}, {at(23, 0), false},
		// 01:30 UTC is 08:30 WIB.
		{time.Date(2026, 11, 25, 1, 30, 0, 0, time.UTC), true},
	}
	for _, c := range cases {
		if got := InSendWindow(c.t, 8, 20); got != c.want {
			t.Errorf("InSendWindow(%s) = %v; want %v", c.t, got, c.want)
		}
	}
}

func TestDayStartWIB(t *testing.T) {
	// 18:00 UTC on the 25th is already 01:00 WIB on the 26th.
	got := DayStartWIB(time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC))
	want := time.Date(2026, 11, 26, 0, 0, 0, 0, WIB)
	if !got.Equal(want) {
		t.Errorf("DayStartWIB = %s; want %s", got, want)
	}
}

func TestNextGap(t *testing.T) {
	if g := NextGap(time.Minute, 0, nil); g != time.Minute {
		t.Errorf("no jitter: %s", g)
	}
	max := func(n int64) int64 { return n - 1 }
	if g := NextGap(time.Minute, 10*time.Second, max); g != 70*time.Second {
		t.Errorf("max jitter: %s", g)
	}
	zero := func(int64) int64 { return 0 }
	if g := NextGap(time.Minute, 10*time.Second, zero); g != time.Minute {
		t.Errorf("min jitter: %s", g)
	}
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"event":"device.logged_out"}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifySignature("s3cret", body, sig) {
		t.Error("valid signature rejected")
	}
	if VerifySignature("other", body, sig) || VerifySignature("", body, sig) || VerifySignature("s3cret", body, "sha256=zz") {
		t.Error("invalid signature accepted")
	}
}
