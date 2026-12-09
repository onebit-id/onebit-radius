package cdata

import (
	"bufio"
	"context"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"radius/backend/internal/olt"
)

func TestParseClock(t *testing.T) {
	cases := []struct {
		out  string
		want time.Time
	}{
		{"  2026-11-19 17:52:25 +0800 GMT\n", time.Date(2026, 11, 19, 9, 52, 25, 0, time.UTC)},
		{"2026-11-19 17:52:25 -0130", time.Date(2026, 11, 19, 19, 22, 25, 0, time.UTC)},
		{"2026-11-19 17:52:25", time.Date(2026, 11, 19, 17, 52, 25, 0, time.UTC)},
	}
	for _, c := range cases {
		got, err := parseClock(c.out)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("parseClock(%q) = %v, %v; ingin %v", c.out, got, err, c.want)
		}
	}
	if _, err := parseClock("% Unknown command."); err == nil {
		t.Error("output tanpa jam harus error")
	}
}

// FetchStatus reads the clock after the ONT table; a clock it cannot read
// leaves the ONU list intact.
func TestFetchStatusReadsClock(t *testing.T) {
	table, err := os.ReadFile("testdata/ont_info_all.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		clockOut string
		want     *time.Time
	}{
		{"  2026-11-19 17:52:25 +0800 GMT\n", ptr(time.Date(2026, 11, 19, 9, 52, 25, 0, time.UTC))},
		{"% Unknown command.\n", nil},
	} {
		addr := fakeCData(t, func(cmd string) string {
			switch cmd {
			case DefaultCmdONUs:
				return string(table)
			case DefaultCmdClock:
				return tc.clockOut
			}
			return ""
		})
		d := Driver{Config: Default().Config}
		d.Config.NeedEnable = false
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		snap, err := d.FetchStatus(ctx, olt.Target{Addr: addr, Username: "a", Password: "b"})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.ONUs) != 10 {
			t.Fatalf("ONU = %d, ingin 10", len(snap.ONUs))
		}
		if (snap.DeviceClock == nil) != (tc.want == nil) || (tc.want != nil && !snap.DeviceClock.Equal(*tc.want)) {
			t.Fatalf("jam = %v, ingin %v", snap.DeviceClock, tc.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

// fakeCData serves one session on a prompt that needs no enable.
func fakeCData(t *testing.T, respond func(cmd string) string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		write := func(s string) { c.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))) }
		read := func() (string, bool) {
			line, err := r.ReadString('\n')
			return strings.TrimRight(line, "\r\n"), err == nil
		}
		write("Login: ")
		read()
		write("Password: ")
		read()
		write("\nOLT#")
		for {
			cmd, ok := read()
			if !ok {
				return
			}
			write(cmd + "\n" + respond(cmd) + "OLT#")
		}
	}()
	return ln.Addr().String()
}
