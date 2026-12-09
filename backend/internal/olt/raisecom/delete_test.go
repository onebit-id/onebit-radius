package raisecom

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

const deleteOnline = `ONU ID     State       Distance(m)      Login Date           Logout Date          Logout Reason
--------------------------------------------------------------------------------------------------------------
1/3/1      offline     -                2026-10-01,16:01:20  2026-10-02,16:00:42  Dying gasp
1/3/2      offline     -                2026-10-01,16:01:20  2026-10-02,16:00:42  Dying gasp
1/3/3      online      1200             2026-10-01,16:01:20  2026-10-02,16:00:42  Dying gasp
1/4/5      offline     -                2026-10-01,16:01:20  2026-10-02,16:00:42  Branch fiber cut
`

const deleteCreation = `ONU ID    SN                  Device Type           Creation Date          Line Profile         Service Profile        Description
                                                                           ID      name         ID      name
----------------------------------------------------------------------------------------------------------------------------------
1/3/1     RCMG0000000A        HT803G-1GE            2025-01-06,10:43:17    10      Inet         10      Inet           satu
1/3/2     RCMG0000000B        HT803G-1GE            2025-01-06,10:43:17    10      Inet         10      Inet           dua
1/3/3     RCMG0000000C        HT803G-1GE            2025-01-06,10:43:17    10      Inet         10      Inet           tiga
1/4/5     RCMG0000000D        HT803G-1GE            2025-01-06,10:43:17    10      Inet         10      Inet           empat
`

// The driver re-checks the device, deletes only ONUs that are still offline
// with the same serial, and reports a refused command per ONU.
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
		read := func() string {
			line, _ := r.ReadString('\n')
			return strings.TrimRight(line, "\r\n")
		}
		write := func(s string) { c.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))) }
		write("Login: ")
		read()
		write("Password: ")
		read()
		write("\nOLT#")
		mode := ""
		var got []string
		for {
			cmd := read()
			if cmd == "" {
				break
			}
			got = append(got, cmd)
			out := ""
			switch {
			case cmd == cmdOnline:
				out = deleteOnline
			case cmd == cmdCreation:
				out = deleteCreation
			case cmd == "config":
				mode = "(config)"
				out = "  %Enter configuration node,end with Ctrl+Z or command \"quit\".\n"
			case strings.HasPrefix(cmd, "interface gpon-olt "):
				mode = "(config-gpon-olt:" + strings.TrimPrefix(cmd, "interface gpon-olt ") + ")"
			case cmd == "no create gpon-onu 5":
				out = "Error: ONU is being configured\n"
			case cmd == "exit":
				mode = "(config)"
			case cmd == "end":
				mode = ""
			}
			write(cmd + "\n" + out + "OLT" + mode + "#")
			if cmd == "end" {
				break
			}
		}
		served <- got
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	refs := []olt.ONURef{
		{PONPort: "1/3", ONUID: 1, Serial: "RCMG0000000A"},
		{PONPort: "1/3", ONUID: 2, Serial: "RCMG0000000X"},
		{PONPort: "1/3", ONUID: 3, Serial: "RCMG0000000C"},
		{PONPort: "1/3", ONUID: 9, Serial: "RCMG0000000Z"},
		{PONPort: "1/4", ONUID: 5, Serial: "RCMG0000000D"},
	}
	outcomes, err := Driver{}.DeleteOfflineONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "admin", Password: "pw"}, refs)
	if err != nil {
		t.Fatal(err)
	}
	failed := []bool{false, true, true, true, true}
	for i, o := range outcomes {
		if (o.Error != "") != failed[i] || o.ONURef != refs[i] {
			t.Errorf("outcome %d: %+v", i, o)
		}
	}
	want := []string{cmdOnline, cmdCreation, "config",
		"interface gpon-olt 1/3", "no create gpon-onu 1", "exit",
		"interface gpon-olt 1/4", "no create gpon-onu 5", "exit", "end"}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("perintah:\n got %q\nwant %q", got, want)
	}
}

// Nothing is configured when no requested ONU passes the check.
func TestCheckDeletableNothingApproved(t *testing.T) {
	current := []olt.ONU{{PONPort: "1/3", ONUID: 1, Serial: "A", Status: olt.StatusOnline}}
	outcomes, approved := checkDeletable([]olt.ONURef{{PONPort: "1/3", ONUID: 1, Serial: "A"}}, current)
	if len(approved) != 0 || outcomes[0].Error == "" {
		t.Fatalf("approved = %v, outcomes = %+v", approved, outcomes)
	}
}
