package raisecom

import (
	"bufio"
	"context"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"radius/backend/internal/olt"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func intPtr(n int) *int { return &n }

func floatPtr(f float64) *float64 { return &f }

func TestParseJoinsTables(t *testing.T) {
	onus, err := parse(fixture(t, "online.txt"), fixture(t, "creation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(onus) != 5 {
		t.Fatalf("jumlah ONU = %d", len(onus))
	}
	want := olt.ONU{
		PONPort: "1/3", ONUID: 14, Serial: "RCMG00000014", DeviceType: "HT803G-WS2(N)",
		Description: "SEKOLAH-CONTOH", Status: olt.StatusOnline, RawState: "online", DistanceM: intPtr(8972),
		LastLoginAt: "2026-10-24 09:02:56", LastDownAt: "2026-10-24 08:36:36", LastDownReason: "Dying gasp",
	}
	if !reflect.DeepEqual(onus[3], want) {
		t.Fatalf("ONU:\n%+v\nwant:\n%+v", onus[3], want)
	}
	if onus[4].LastDownReason != "Branch fiber cut" {
		t.Fatalf("spasi akhir alasan: %q", onus[4].LastDownReason)
	}
	if onus[0].Description != "lokasi.contoh.satu|ABC" {
		t.Fatalf("deskripsi: %q", onus[0].Description)
	}
}

// Offline rows have not been seen on a real device yet; these shapes are guesses
// that must at least keep the ONU visible rather than fail the whole poll.
func TestParseStatesAndBlankCells(t *testing.T) {
	header := "ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason\n---\n"
	onlineOut := header +
		"1/3/1      offline     10168            2026-10-20,16:01:20  2026-10-25,08:00:00  Dying gasp\n" +
		"1/3/2      offline     0                --                   --                   --\n" +
		"1/3/3      offline\n" +
		"1/3/4      deactive    0                0000-00-00,00:00:00  0000-00-00,00:00:00\n"
	creationOut := "ONU ID    SN   Device Type\n---\n" +
		"1/3/1     SN1  HT803G  2025-01-01,00:00:00  18  WS2  18  WS2  KLIEN SATU\n" +
		"1/3/9     SN9  HT803G  2025-01-01,00:00:00  18  WS2  18  WS2\n"
	onus, err := parse(onlineOut, creationOut)
	if err != nil {
		t.Fatal(err)
	}
	if len(onus) != 5 {
		t.Fatalf("jumlah ONU = %d: %+v", len(onus), onus)
	}
	if n := onus[0]; n.Status != olt.StatusOffline || n.LastDownAt != "2026-10-25 08:00:00" || n.LastDownReason != "Dying gasp" || n.Description != "KLIEN SATU" {
		t.Fatalf("offline: %+v", n)
	}
	if n := onus[1]; n.LastLoginAt != "" || n.LastDownAt != "" || n.LastDownReason != "" {
		t.Fatalf("sel kosong: %+v", n)
	}
	if n := onus[3]; n.Status != olt.StatusUnknown || n.RawState != "deactive" || n.LastDownAt != "" {
		t.Fatalf("state tidak dikenal: %+v", n)
	}
	if n := onus[4]; n.ONUID != 9 || n.Status != olt.StatusUnknown || n.Serial != "SN9" || n.Description != "" {
		t.Fatalf("hanya di tabel creation: %+v", n)
	}
}

func TestParseRejectsUnknownOutput(t *testing.T) {
	for name, out := range map[string][2]string{
		"device error":   {"% Unknown command", fixture(t, "creation.txt")},
		"creation error": {fixture(t, "online.txt"), "% Unknown command"},
		"malformed row":  {fixture(t, "online.txt"), fixture(t, "creation.txt") + "\n1/3/99 baris-rusak\n"},
		"duplicate onu":  {fixture(t, "online.txt") + "\n1/3/1  online  1\n", fixture(t, "creation.txt")},
	} {
		if onus, err := parse(out[0], out[1]); err == nil {
			t.Errorf("%s: seharusnya error, dapat %d ONU", name, len(onus))
		}
	}
}

func TestParseEmptyTable(t *testing.T) {
	onus, err := parse("ONU ID State Distance(m)\n---\n", "ONU ID SN Device Type\n---\n")
	if err != nil || len(onus) != 0 {
		t.Fatalf("onus = %v, err = %v", onus, err)
	}
}

// Full session: login, enable with the same password, two paged commands.
func TestFetchONUsSession(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	online, creation, transceiver := fixture(t, "online.txt"), fixture(t, "creation.txt"), fixture(t, "transceiver.txt")
	served := make(chan []string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		read := func() string {
			line, _ := r.ReadString('\n')
			return strings.TrimRight(line, "\r\n")
		}
		var got []string
		write := func(s string) { c.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))) }
		write("Login: ")
		got = append(got, read())
		write("Password: ")
		got = append(got, read())
		write("\nOLT-ISCOM-Test>")
		got = append(got, read())
		write("enable\nPassword: ")
		got = append(got, read())
		write("\nOLT-ISCOM-Test#")
		for _, out := range []string{online, creation, transceiver} {
			cmd := read()
			got = append(got, cmd)
			lines := strings.SplitAfterN(out, "\n", 3)
			write(cmd + "\n" + lines[0] + lines[1] + "--More (CTRL+C break)--")
			r.ReadByte()
			write("\r                       \r" + lines[2] + "OLT-ISCOM-Test#")
		}
		served <- got
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	onus, err := Driver{}.FetchONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "admin", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if len(onus) != 5 || onus[0].Description != "lokasi.contoh.satu|ABC" || onus[0].LastDownReason != "Branch fiber cut" {
		t.Fatalf("hasil: %+v", onus)
	}
	want := []string{"admin", "pw", "enable", "pw", cmdOnline, cmdCreation, cmdTransceiver}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("urutan input: %q", got)
	}
}

// Some OLTs land in a privileged or config prompt right after login, so the
// driver must not send enable. The fake device records every line it receives.
func TestFetchONUsWithoutEnable(t *testing.T) {
	online, creation := fixture(t, "online.txt"), fixture(t, "creation.txt")
	for _, prompt := range []string{"OLT-ISCOM-Test#", "OLT-ISCOM-Test(config)#"} {
		t.Run(prompt, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			served := make(chan []string, 1)
			go func() {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				r := bufio.NewReader(c)
				read := func() string {
					line, _ := r.ReadString('\n')
					return strings.TrimRight(line, "\r\n")
				}
				write := func(s string) { c.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))) }
				var got []string
				write("Login: ")
				got = append(got, read())
				write("Password: ")
				got = append(got, read())
				write("\n" + prompt)
				for i := 0; i < 3; i++ {
					cmd := read()
					got = append(got, cmd)
					out := creation
					switch cmd {
					case cmdOnline:
						out = online
					case cmdTransceiver:
						out = fixture(t, "transceiver.txt")
					}
					write(cmd + "\n" + out + prompt)
				}
				served <- got
			}()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			onus, err := Driver{}.FetchONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "admin", Password: "pw"})
			if err != nil {
				t.Fatal(err)
			}
			if len(onus) != 5 {
				t.Fatalf("jumlah ONU = %d", len(onus))
			}
			want := []string{"admin", "pw", cmdOnline, cmdCreation, cmdTransceiver}
			if got := <-served; !reflect.DeepEqual(got, want) {
				t.Fatalf("urutan input: %q", got)
			}
		})
	}
}

// rewrap undoes the wrapping in the fixture and hard-wraps at another width.
func rewrap(wrapped string, from, to int) string {
	var logical []string
	lines := strings.Split(wrapped, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		for last := line; len(last) == from && i+1 < len(lines); {
			i++
			last = lines[i]
			line += last
		}
		logical = append(logical, line)
	}
	var b strings.Builder
	for _, line := range logical {
		for to > 0 && len(line) > to {
			b.WriteString(line[:to] + "\n")
			line = line[to:]
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func TestParseCreationNewFirmware(t *testing.T) {
	wrapped := fixture(t, "creation_v2_wrapped.txt")
	onlineOut := "ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason\n---\n" +
		"1/0/1/1    online      1000             2026-10-20,16:01:20  2026-10-20,16:00:42  Dying gasp\n" +
		"1/0/1/4    offline     2000             2026-10-20,16:01:20  2026-10-25,08:00:00  Branch fiber cut\n"
	for name, out := range map[string]string{
		"as received":    wrapped,
		"wrapped at 126": rewrap(wrapped, 130, 126),
		"wrapped at 80":  rewrap(wrapped, 130, 80),
		"not wrapped":    rewrap(wrapped, 130, 0),
	} {
		t.Run(name, func(t *testing.T) {
			onus, err := parse(onlineOut, out)
			if err != nil {
				t.Fatal(err)
			}
			if len(onus) != 4 {
				t.Fatalf("jumlah ONU = %d: %+v", len(onus), onus)
			}
			first, second := onus[0], onus[1]
			if first.PONPort != "1/0/1" || first.ONUID != 1 || first.Serial != "CDTC00000001" || first.DeviceType != "" || first.Description != "" {
				t.Fatalf("ONU pertama: %+v", first)
			}
			if second.Serial != "RCMG00000004" || second.DeviceType != "HT803G-WS2(N)" || second.Status != olt.StatusOffline || second.LastDownReason != "Branch fiber cut" {
				t.Fatalf("ONU kedua: %+v", second)
			}
			if n := onus[3]; n.ONUID != 10 || n.Serial != "CDTC00000010" || n.DeviceType != "FD512XW-R460" || n.Status != olt.StatusUnknown {
				t.Fatalf("ONU keempat: %+v", n)
			}
		})
	}
}

func TestWrappedOnlineReasonIsRejoined(t *testing.T) {
	header := "ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason\n"
	row := "1/0/1/1    online      1000             2026-10-20,16:01:20  2026-10-20,16:00:42  Backbone fiber cut"
	out := header + strings.Repeat("-", 90) + "\n" + row[:90] + "\n" + row[90:] + "\nTotal: 1\n"
	rows, _, err := parseOnline(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := rows["1/0/1/1"].reason; got != "Backbone fiber cut" {
		t.Fatalf("alasan: %q", got)
	}
}

const onlineV2 = "ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason\n---\n" +
	"1/0/1/1    online      1000             2026-10-20,16:01:20  2026-10-20,16:00:42  Dying gasp\n" +
	"1/0/1/4    offline     2000             2026-10-20,16:01:20  2026-10-25,08:00:00  Branch fiber cut\n" +
	"1/0/1/5    online      1000             2026-10-20,16:01:20  2026-10-20,16:00:42  Dying gasp\n" +
	"1/0/1/10   offline     0\n"

func TestHasDescriptionColumn(t *testing.T) {
	if !hasDescriptionColumn(fixture(t, "creation.txt")) {
		t.Error("format lama punya kolom Description")
	}
	if hasDescriptionColumn(fixture(t, "creation_v2_wrapped.txt")) {
		t.Error("format baru tidak punya kolom Description")
	}
	// Wrapped mid-word: the separator comes after both header pieces.
	if !hasDescriptionColumn("ONU ID  SN  Device Type  Descr\niption\n----\n1/1/1 x\n") {
		t.Error("header yang terpotong harus tetap dikenali")
	}
}

func TestParseDescriptions(t *testing.T) {
	got, err := parseDescriptions(fixture(t, "description.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got["1/0/1/1"] != "pelanggan-satu@contoh.id" || got["1/0/1/4"] != "2000000009" || got["1/0/1/5"] != "" {
		t.Fatalf("deskripsi: %v", got)
	}
	if _, err := parseDescriptions("% Unknown command"); err == nil {
		t.Fatal("output tanpa tabel seharusnya error")
	}
}

// fakeDevice serves a session on a prompt that needs no enable and records input.
func fakeDevice(t *testing.T, respond func(cmd string) string) (string, <-chan []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	served := make(chan []string, 1)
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
		write("\nOLT-Uji#")
		var got []string
		for {
			cmd, ok := read()
			if !ok {
				served <- got
				return
			}
			got = append(got, cmd)
			write(cmd + "\n" + respond(cmd) + "OLT-Uji#")
		}
	}()
	return ln.Addr().String(), served
}

func fetch(t *testing.T, addr string) []olt.ONU {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	onus, err := Driver{}.FetchONUs(ctx, olt.Target{Addr: addr, Username: "a", Password: "b"})
	if err != nil {
		t.Fatal(err)
	}
	return onus
}

func TestFetchONUsReadsSeparateDescriptions(t *testing.T) {
	descriptions, creation := fixture(t, "description.txt"), fixture(t, "creation_v2_wrapped.txt")
	addr, served := fakeDevice(t, func(cmd string) string {
		switch cmd {
		case cmdOnline:
			return onlineV2
		case cmdCreation:
			return creation
		default:
			return descriptions
		}
	})
	onus := fetch(t, addr)
	byID := map[int]olt.ONU{}
	for _, n := range onus {
		byID[n.ONUID] = n
	}
	if byID[1].Description != "pelanggan-satu@contoh.id" || byID[4].Description != "2000000009" {
		t.Fatalf("klien: %+v", byID)
	}
	if byID[5].Description != "" || byID[10].Description != "" {
		t.Fatalf("deskripsi kosong: %q %q", byID[5].Description, byID[10].Description)
	}
	if byID[4].Status != olt.StatusOffline || byID[4].Serial != "RCMG00000004" {
		t.Fatalf("data lain harus tetap: %+v", byID[4])
	}
	if len(onus) != 4 {
		t.Fatalf("baris deskripsi tanpa ONU tidak boleh menambah ONU: %d", len(onus))
	}
	if got := <-served; !reflect.DeepEqual(got, []string{cmdOnline, cmdCreation, cmdDescription, cmdTransceiver}) {
		t.Fatalf("command: %q", got)
	}
}

func TestFetchONUsSkipsDescriptionCommandWhenTableHasIt(t *testing.T) {
	online, creation := fixture(t, "online.txt"), fixture(t, "creation.txt")
	addr, served := fakeDevice(t, func(cmd string) string {
		if cmd == cmdOnline {
			return online
		}
		return creation
	})
	if onus := fetch(t, addr); onus[0].Description != "lokasi.contoh.satu|ABC" {
		t.Fatalf("klien: %+v", onus[0])
	}
	if got := <-served; !reflect.DeepEqual(got, []string{cmdOnline, cmdCreation, cmdTransceiver}) {
		t.Fatalf("command: %q", got)
	}
}

func TestFetchONUsKeepsStatusWhenDescriptionsUnavailable(t *testing.T) {
	creation := fixture(t, "creation_v2_wrapped.txt")
	addr, _ := fakeDevice(t, func(cmd string) string {
		switch cmd {
		case cmdOnline:
			return onlineV2
		case cmdCreation:
			return creation
		default:
			return "% Unknown command\n"
		}
	})
	onus := fetch(t, addr)
	if len(onus) != 4 || onus[0].Status != olt.StatusOnline || onus[0].Description != "" {
		t.Fatalf("hasil: %+v", onus)
	}
}

func TestParseTransceivers(t *testing.T) {
	rows, err := parseTransceivers(fixture(t, "transceiver.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 7 {
		t.Fatalf("jumlah baris = %d", len(rows))
	}
	got := rows["1/0/1/5"]
	want := olt.Transceiver{
		TemperatureC: floatPtr(40), VoltageMV: floatPtr(3240), BiasMA: floatPtr(9.7),
		TxPowerDBm: floatPtr(2), RxPowerDBm: floatPtr(-17.2),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("baris terbaca: %+v", got)
	}
	// -30.0 dBm next to empty module values is a placeholder, not a reading.
	if rows["1/0/1/1"] != (olt.Transceiver{}) {
		t.Fatalf("baris tanpa pembacaan: %+v", rows["1/0/1/1"])
	}
}

func TestParseTransceiversRejectsUnknownOutput(t *testing.T) {
	for name, out := range map[string]string{
		"tanpa tabel":  "% Unknown command\n",
		"bukan angka":  "ONUID Temp Voltage Bias Tx Rx\n---\n1/1/1 40 3240 9.7 2.0 rusak\n",
		"kolom kurang": "ONUID Temp Voltage Bias Tx Rx\n---\n1/1/1 40 3240\n",
	} {
		if _, err := parseTransceivers(out); err == nil {
			t.Errorf("%s: seharusnya error", name)
		}
	}
}

func TestFetchONUsAppliesTransceivers(t *testing.T) {
	online := "ONU ID  State  Distance(m)\n---\n1/0/1/5  online  100\n1/0/1/6  offline\n"
	creation := "ONU ID  SN  Device Type\n---\n1/0/1/5  SN5  HT803G  2025-01-01,00:00:00  18  WS2  18  WS2  KLIEN\n"
	transceiver := fixture(t, "transceiver.txt")
	addr, _ := fakeDevice(t, func(cmd string) string {
		switch cmd {
		case cmdOnline:
			return online
		case cmdCreation:
			return creation
		default:
			return transceiver
		}
	})
	onus := fetch(t, addr)
	if rx := onus[0].RxPowerDBm; rx == nil || *rx != -17.2 {
		t.Fatalf("ONU online: %+v", onus[0])
	}
	if onus[1].Transceiver != (olt.Transceiver{}) {
		t.Fatalf("ONU offline: %+v", onus[1])
	}
}

// Optical readings are extras: without them, status must still be saved, and a
// missing description command must not stop them being read.
func TestFetchONUsKeepsStatusWhenTransceiverUnavailable(t *testing.T) {
	creation := fixture(t, "creation_v2_wrapped.txt")
	addr, served := fakeDevice(t, func(cmd string) string {
		switch cmd {
		case cmdOnline:
			return onlineV2
		case cmdCreation:
			return creation
		default:
			return "% Unknown command\n"
		}
	})
	onus := fetch(t, addr)
	if len(onus) != 4 || onus[0].Status != olt.StatusOnline || onus[0].Transceiver != (olt.Transceiver{}) {
		t.Fatalf("hasil: %+v", onus)
	}
	if got := <-served; !reflect.DeepEqual(got, []string{cmdOnline, cmdCreation, cmdDescription, cmdTransceiver}) {
		t.Fatalf("command: %q", got)
	}
}

func TestParseCreation6800AndMergedProfiles(t *testing.T) {
	creation6800 := ` OnuID          SN                OnuType(Act)          DeviceType          CreationDate             State     LineProfile              ServiceProfile           Protectside
                                                                                                               ID      Name             ID      Name             
--------------------------------------------------------------------------------------------------------------------------------------------------------------------------
 1/0/1/1        RCMG1A586C36      gpon(gpon)            HT803-GP-N          2026-10-09,10:42:48      active    23      CONTOHNET-1      23      CTH              --
 1/0/1/3        CDTCA6E32403      gpon(--)              --                  2026-07-22,15:22:30      active    235     ACS-CTH          235     ACS-CTH          --
`
	rows, _, err := parseCreation(creation6800)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("jumlah baris 6800 = %d, ingin 2", len(rows))
	}
	if rows["1/0/1/1"].serial != "RCMG1A586C36" || rows["1/0/1/1"].deviceType != "HT803-GP-N" {
		t.Fatalf("baris 1/0/1/1: %+v", rows["1/0/1/1"])
	}
	if rows["1/0/1/3"].serial != "CDTCA6E32403" || rows["1/0/1/3"].deviceType != "" {
		t.Fatalf("baris 1/0/1/3: %+v", rows["1/0/1/3"])
	}

	creationMerged := `ONU ID    SN                  Device Type           Creation Date          State     Line Profile             Service Profile          Description
                                                                           ID      name                     ID      name
--------------------------------------------------------------------------------------------------------------------------------------------------------------------------
3/1/1     RCMG3AC85EA9        HT803G-WS2(N)         2026-10-24,00:39:27    active    23      LINE-CONTOHNET-123       SERV-CONTOHNET-12000000010@contohnet.id
`
	merged, _, err := parseCreation(creationMerged)
	if err != nil {
		t.Fatal(err)
	}
	if merged["3/1/1"].serial != "RCMG3AC85EA9" || merged["3/1/1"].deviceType != "HT803G-WS2(N)" {
		t.Fatalf("baris merged: %+v", merged["3/1/1"])
	}
	if merged["3/1/1"].description != "2000000010@contohnet.id" {
		t.Fatalf("deskripsi merged: %q, ingin 2000000010@contohnet.id", merged["3/1/1"].description)
	}

	userTable := `ONU ID    SN                  Device Type           Creation Date          State           Line Profile         Service Profile        Description
                                                                                           ID      name         ID      name                      
----------------------------------------------------------------------------------------------------------------------------------
3/1/1     RCMG3B2028D3        HT803G-WS2(N)         2000-01-01,07:01:24    active          23      LINE-CONTOHNET-123      SERV-CONTOHNET-1200000011@contohnet.id
3/1/20    CDTCA6D24C59        FD512XW-R460          2000-01-01,07:01:26    active          235     ACS-CTH      235     ACS-CTH        200000012@contohnet.id
`
	userParsed, _, err := parseCreation(userTable)
	if err != nil {
		t.Fatal(err)
	}
	if userParsed["3/1/1"].description != "200000011@contohnet.id" {
		t.Fatalf("3/1/1 description = %q, want 200000011@contohnet.id", userParsed["3/1/1"].description)
	}
	if userParsed["3/1/20"].description != "200000012@contohnet.id" {
		t.Fatalf("3/1/20 description = %q, want 200000012@contohnet.id", userParsed["3/1/20"].description)
	}
}

func TestFetchONUsPerONUTransceiver(t *testing.T) {
	onlineOut := "ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason\n---\n" +
		"1/3/1      online      100              2026-10-01,10:00:00  --                   --\n" +
		"1/3/2      offline     -                2026-10-01,10:00:00  2026-10-02,10:00:00  Dying gasp\n"
	creationOut := "ONU ID    SN   Device Type\n---\n" +
		"1/3/1     SN1  HT803G  2025-01-01,00:00:00  18  WS2  18  WS2  KLIEN SATU\n" +
		"1/3/2     SN2  HT803G  2025-01-01,00:00:00  18  WS2  18  WS2  KLIEN DUA\n"
	tr131 := `ONU ID          Temp(??)      Voltage(mV)   Bias(mA)      TxPower(dbm)    RxPower(dbm) 
------------------------------------------------------------------------------------------
1/3/1           31            3260            17.6           1.6           -24.0
`
	addr, served := fakeDevice(t, func(cmd string) string {
		switch cmd {
		case cmdOnline:
			return onlineOut
		case cmdCreation:
			return creationOut
		case "show gpon-onu 1/3/1 transceiver":
			return tr131
		default:
			return "% Unknown command\n"
		}
	})
	drv, err := NewDriver(TemplateInput{
		NeedEnable:     true,
		CmdTransceiver: "show gpon-onu {onu} transceiver",
	})
	if err != nil {
		t.Fatal(err)
	}
	onus, err := drv.FetchONUs(context.Background(), olt.Target{Addr: addr, Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if onus[0].RxPowerDBm == nil || *onus[0].RxPowerDBm != -24.0 || *onus[0].TemperatureC != 31 {
		t.Fatalf("transceiver 1/3/1: %+v", onus[0].Transceiver)
	}
	want := []string{cmdOnline, cmdCreation, "show gpon-onu 1/3/1 transceiver"}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("command:\n got %q\nwant %q", got, want)
	}
}

// ONUs without line/service profiles print "n/a" in the profile columns.
func TestParseCreation6800WithoutProfiles(t *testing.T) {
	creation := ` OnuID          SN                OnuType(Act)          DeviceType          CreationDate             State     LineProfile              ServiceProfile           Protectside
                                                                                                               ID      Name             ID      Name             
--------------------------------------------------------------------------------------------------------------------------------------------------------------------------
 1/0/1/1        RCMG1A587E02      gpon(gpon)            HT803-GP-N          2026-09-21,19:23:40      active    3       KOMINFO          3       KOMINFO          --
 1/0/1/7        CDTC1D8128D8      gpon(--)              --                  2026-09-21,19:23:40      active    235     ACS-CTH          235     ACS-CTH          --
 1/0/2/6        RCMG3AC04A06      gpon(--)              --                  2026-09-21,19:23:40      active    n/a     n/a              n/a     n/a              --
 1/0/2/7        RCMG3AC04A07      gpon(gpon)            HT803G-WS2(N)       2026-09-21,19:23:40      active    --      --               --      --               --
`
	rows, _, err := parseCreation(creation)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("jumlah baris = %d, ingin 4", len(rows))
	}
	if r := rows["1/0/2/6"]; r.serial != "RCMG3AC04A06" || r.deviceType != "" || r.description != "" {
		t.Fatalf("baris 1/0/2/6: %+v", r)
	}
	if r := rows["1/0/2/7"]; r.serial != "RCMG3AC04A07" || r.deviceType != "HT803G-WS2(N)" {
		t.Fatalf("baris 1/0/2/7: %+v", r)
	}
}

// The migration that updates stored templates must carry the code's default.
func TestCreationRegexMigrationMatchesDefault(t *testing.T) {
	sql, err := os.ReadFile("../../store/migrations/023_creation_profile_na.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sql), "SET creation_row_re = '"+creationRowRe.String()+"'") {
		t.Fatal("023_creation_profile_na.sql tidak memakai creationRowRe terbaru")
	}
}
