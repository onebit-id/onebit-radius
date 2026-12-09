package raisecom

import (
	"testing"
	"time"
)

func TestParseClock(t *testing.T) {
	out := "------------------------------------------------------------\n" +
		" Clock               : 2026-11-18 16:31:53 \n" +
		" Time zone           : UTC +07:00\n"
	got, err := parseClock(out)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 18, 16, 31, 53, 0, time.FixedZone("", 7*3600))
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// 16:31:53 at +07:00 is 09:31:53 UTC.
	if got.UTC().Hour() != 9 {
		t.Fatalf("UTC hour = %d", got.UTC().Hour())
	}
}

func TestParseClockNegativeAndNoZone(t *testing.T) {
	neg, err := parseClock(" Clock : 2026-01-02 03:04:05\n Time zone : UTC -05:30\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, off := neg.Zone(); off != -(5*3600 + 30*60) {
		t.Fatalf("offset = %d", off)
	}
	// Without a zone line, the time is read as UTC.
	noZone, err := parseClock(" Clock : 2026-01-02 03:04:05\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, off := noZone.Zone(); off != 0 {
		t.Fatalf("offset tanpa zona = %d", off)
	}
}

func TestParseClockSystemTimeFormat(t *testing.T) {
	out := "#show clock \r\n" +
		"Current system time:  Nov-19-2026  12:43:33 \r\n" +
		"Timezone offset: +07:00:00\r\n" +
		"Summer time recurring: Disable\r\n"
	got, err := parseClock(out)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 19, 12, 43, 33, 0, time.FixedZone("", 7*3600))
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, off := got.Zone(); off != 7*3600 {
		t.Fatalf("offset = %d", off)
	}
	// Single-digit day and a negative offset.
	got, err = parseClock("Current system time:  Jan-5-2027  01:02:03\nTimezone offset: -05:30:00\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2027, 1, 5, 1, 2, 3, 0, time.FixedZone("", -(5*3600+30*60))); !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseClockRejectsJunk(t *testing.T) {
	if _, err := parseClock("% Unknown command\n"); err == nil {
		t.Fatal("harus gagal tanpa baris jam")
	}
}
