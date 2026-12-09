package raisecom

import (
	"bufio"
	"context"
	"errors"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"radius/backend/internal/olt"
)

const activateCreationHead = `ONU ID    SN                  Device Type           Creation Date          Line Profile         Service Profile        Description
                                                                           ID      name         ID      name
----------------------------------------------------------------------------------------------------------------------------------
1/3/1     RCMG0000000A        HT803G-1GE            2025-01-06,10:43:17    23      JJG-1        23      JJG-1          satu
1/3/3     RCMG0000000C        HT803G-1GE            2025-01-06,10:43:17    23      JJG-1        23      JJG-1          tiga
`

const activateCreatedRow = "1/3/2     RCMG0000000N        HT803G-1GE            2026-11-22,10:43:17    245     ACS-24ION    245     ACS-24ION      2400000001@contoh.id\n"

// fakeOLT answers like a Raisecom CLI. refuse makes the command that starts
// with it fail. It returns the commands it received.
func fakeOLT(t *testing.T, refuse string) (string, <-chan []string) {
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
		read := func() (string, bool) {
			line, err := r.ReadString('\n')
			return strings.TrimRight(line, "\r\n"), err == nil
		}
		write := func(s string) { c.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))) }
		write("Login: ")
		read()
		write("Password: ")
		read()
		write("\nOLT#")
		created := false
		mode := ""
		var got []string
		for {
			cmd, ok := read()
			if !ok {
				break
			}
			got = append(got, cmd)
			out := ""
			switch {
			case refuse != "" && strings.HasPrefix(cmd, refuse):
				out = "Error: parameter invalid\n"
			case cmd == cmdCreation:
				out = activateCreationHead
				if created {
					out += activateCreatedRow
				}
			case cmd == "config":
				mode = "(config)"
				out = "  %Enter configuration node,end with Ctrl+Z or command \"quit\".\n"
			case strings.HasPrefix(cmd, "create gpon-onu "):
				created = true
			case strings.HasPrefix(cmd, "interface "), strings.HasPrefix(cmd, "gpon-onu "):
				mode = "(config-x)"
			case cmd == "exit":
				mode = "(config)"
			case cmd == "end":
				mode = ""
			}
			write(cmd + "\n" + out + "OLT" + mode + "#")
		}
		served <- got
	}()
	return ln.Addr().String(), served
}

func activate(t *testing.T, addr string, req olt.ActivateRequest) (olt.ActivateResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return Driver{}.ActivateONU(ctx, olt.Target{Addr: addr, Username: "admin", Password: "pw"}, req)
}

var activateReq = olt.ActivateRequest{
	PONPort: "1/3", Serial: "RCMG0000000N", LineProfile: 245, ServiceProfile: 245,
	Description: "2400000001@contoh.id", PPPoEUsername: "2400000001@contoh.id", PPPoEPassword: "rahasia123",
	SetPPPoEMode: true,
}

func TestActivateONU(t *testing.T) {
	addr, served := fakeOLT(t, "")
	res, err := activate(t, addr, activateReq)
	if err != nil {
		t.Fatal(err)
	}
	if res.ONUID != 2 {
		t.Fatalf("ID otomatis harus ID kosong terendah (2), dapat %d", res.ONUID)
	}
	if strings.Contains(res.Transcript, "rahasia123") || !strings.Contains(res.Transcript, "password ******") {
		t.Fatalf("password tidak disamarkan:\n%s", res.Transcript)
	}
	want := []string{cmdCreation, "config",
		"interface gpon-olt 1/3",
		"create gpon-onu 2 sn RCMG0000000N line-profile-id 245 service-profile-id 245",
		"exit",
		"interface gpon-onu 1/3/2", "description 2400000001@contoh.id", "exit",
		"gpon-onu 1/3/2", "iphost 1 mode pppoe", "iphost 1 pppoe username 2400000001@contoh.id password rahasia123", "exit",
		"end", cmdCreation}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("perintah:\n got %q\nwant %q", got, want)
	}
}

func TestActivateONURefusesRegisteredSerialAndUsedID(t *testing.T) {
	addr, served := fakeOLT(t, "")
	req := activateReq
	req.Serial = "rcmg0000000c"
	if _, err := activate(t, addr, req); !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("serial terdaftar: %v", err)
	}
	if got := <-served; len(got) != 1 { // only the creation table: nothing configured
		t.Fatalf("tidak boleh ada konfigurasi: %q", got)
	}

	addr, _ = fakeOLT(t, "")
	req = activateReq
	req.ONUID = 3
	if _, err := activate(t, addr, req); err == nil || !strings.Contains(err.Error(), "sudah dipakai") {
		t.Fatalf("ID terpakai: %v", err)
	}
}

// A refused PPPoE command leaves the ONU created: the ID is reported with the
// error, and config mode is left.
func TestActivateONUPartial(t *testing.T) {
	addr, served := fakeOLT(t, "iphost 1 pppoe")
	res, err := activate(t, addr, activateReq)
	if err == nil || res.ONUID != 2 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if strings.Contains(err.Error(), "rahasia123") || strings.Contains(res.Transcript, "rahasia123") {
		t.Fatal("password bocor di error/transcript")
	}
	got := <-served
	if got[len(got)-1] != "end" {
		t.Fatalf("sesi harus keluar dari mode config: %q", got)
	}
}

// A profile known to be PPPoE on IP host 2: no mode command, the right host.
func TestActivateONUPPPoEIPHost(t *testing.T) {
	addr, served := fakeOLT(t, "")
	req := activateReq
	req.PPPoEIPHost, req.SetPPPoEMode = 2, false
	if _, err := activate(t, addr, req); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(<-served, "\n")
	if strings.Contains(got, "mode pppoe") || !strings.Contains(got, "iphost 2 pppoe username 2400000001@contoh.id password rahasia123") {
		t.Fatalf("perintah:\n%s", got)
	}
}

func TestChooseONUIDFull(t *testing.T) {
	rows := map[string]creationRow{}
	for i := 1; i <= maxONUID; i++ {
		rows["1/3/"+strconv.Itoa(i)] = creationRow{serial: "X" + strconv.Itoa(i)}
	}
	if _, err := chooseONUID(rows, olt.ActivateRequest{PONPort: "1/3", Serial: "NEW"}); err == nil {
		t.Fatal("port penuh harus ditolak")
	}
	// IDs on another port with the same prefix digits do not count.
	id, err := chooseONUID(map[string]creationRow{"1/30/1": {serial: "A"}}, olt.ActivateRequest{PONPort: "1/3", Serial: "NEW"})
	if err != nil || id != 1 {
		t.Fatalf("id=%d err=%v", id, err)
	}
}
