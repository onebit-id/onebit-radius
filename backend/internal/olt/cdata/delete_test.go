package cdata

import (
	"bufio"
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"radius/backend/internal/olt"
)

const deleteONTs = `--------------------------------------------------------------------------------------------------
  F/S P   Channel    ONT    SN               Control  Run     Config    Match     Last       Desc
        (0:10g;1:1g) ID                      flag     state   state     state     down-cause  
--------------------------------------------------------------------------------------------------
  0/2 1      -       2      CDTCA6D61E3B     Active   Offline initial   initial   LOS        satu
  0/2 1      -       3      CDTC1D34182A     Active   Online  success   match     LOS        dua
  0/2 1      -       10     CDTC1DB834E5     Active   Offline initial   initial   dying-gasp tiga
  0/2 4      -       7      CDTC00000007     Active   Offline initial   initial   --         empat
  0/3 1      -       5      CDTC00000005     Active   Offline initial   initial   LOS        lima
`

// The driver re-reads the ONT table, deletes only ONUs that are still offline
// with the same serial inside their frame/slot, and reports a refused command
// per ONU.
func TestDeleteOfflineONUsSession(t *testing.T) {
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
		mode := ""
		var got []string
		for {
			cmd, ok := read()
			if !ok {
				served <- got
				return
			}
			got = append(got, cmd)
			out := ""
			switch {
			case cmd == DefaultCmdONUs:
				out = deleteONTs
			case cmd == "config":
				mode = "(config)"
			case strings.HasPrefix(cmd, "interface gpon "):
				mode = "(config-interface-gpon-" + strings.TrimPrefix(cmd, "interface gpon ") + ")"
			case cmd == "ont delete 1 5":
				out = "Error: ONT is being configured\n"
			case cmd == "exit":
				mode = "(config)"
			}
			write(cmd + "\n" + out + "OLT" + mode + "#")
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	refs := []olt.ONURef{
		{PONPort: "0/2/1", ONUID: 2, Serial: "CDTCA6D61E3B"},  // deleted
		{PONPort: "0/2/1", ONUID: 3, Serial: "CDTC1D34182A"},  // online again
		{PONPort: "0/2/1", ONUID: 10, Serial: "CDTCFFFFFFFF"}, // serial changed
		{PONPort: "0/2/1", ONUID: 99, Serial: "CDTC00000099"}, // gone
		{PONPort: "0/2/4", ONUID: 7, Serial: "cdtc00000007"},  // deleted, serial case differs
		{PONPort: "0/3/1", ONUID: 5, Serial: "CDTC00000005"},  // refused
	}
	d := Driver{Config: Default().Config}
	d.Config.NeedEnable = false
	outcomes, err := d.DeleteOfflineONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "admin", Password: "pw"}, refs)
	if err != nil {
		t.Fatal(err)
	}
	failed := []bool{false, true, true, true, false, true}
	for i, o := range outcomes {
		if (o.Error != "") != failed[i] || o.ONURef != refs[i] {
			t.Errorf("outcome %d: %+v", i, o)
		}
	}
	ln.Close()
	want := []string{DefaultCmdONUs, "config",
		"interface gpon 0/2", "ont delete 1 2", "ont delete 4 7", "exit",
		"interface gpon 0/3", "ont delete 1 5", "exit"}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("perintah:\n got %q\nwant %q", got, want)
	}
}

// Nothing is configured when no requested ONU passes the check.
func TestCheckDeletableNothingApproved(t *testing.T) {
	current := []olt.ONU{{PONPort: "0/2/1", ONUID: 1, Serial: "A", Status: olt.StatusOnline}}
	outcomes, approved := checkDeletable([]olt.ONURef{{PONPort: "0/2/1", ONUID: 1, Serial: "A"}, {PONPort: "1", ONUID: 1, Serial: "A"}}, current)
	if len(approved) != 0 || outcomes[0].Error == "" || outcomes[1].Error == "" {
		t.Fatalf("approved = %v, outcomes = %+v", approved, outcomes)
	}
}

func TestNewDriverDeleteCommand(t *testing.T) {
	if d, err := NewDriver(Input{}); err != nil || d.Config.CmdDeleteONU != DefaultCmdDeleteONU {
		t.Fatalf("default: %q, %v", d.Config.CmdDeleteONU, err)
	}
	// The Raisecom default does not name the PON; it must not reach a C-Data OLT.
	if _, err := NewDriver(Input{CmdDeleteONU: "no create gpon-onu {onu_id}"}); err == nil {
		t.Fatal("command hapus tanpa {pon} harus ditolak")
	}
}
