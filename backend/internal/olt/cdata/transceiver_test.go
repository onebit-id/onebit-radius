package cdata

import (
	"bufio"
	"context"
	"math"
	"net"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"radius/backend/internal/olt"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func near(p *float64, want float64) bool {
	return p != nil && math.Abs(*p-want) < 1e-9
}

func TestParseOpticalInfo(t *testing.T) {
	readings, err := parseTransceivers(fixture(t, "optical_info.txt"), Default().Config)
	if err != nil {
		t.Fatal(err)
	}
	if len(readings) != 6 {
		t.Fatalf("got %d readings, want 6", len(readings))
	}
	r := readings[3]
	if !near(r.RxPowerDBm, -20.32) || !near(r.TxPowerDBm, 1.60) || !near(r.TemperatureC, 34.29) ||
		!near(r.VoltageMV, 3300) || !near(r.BiasMA, 10.45) {
		t.Fatalf("ONT 3 = rx %v tx %v temp %v volt %v bias %v", *r.RxPowerDBm, *r.TxPowerDBm, *r.TemperatureC, *r.VoltageMV, *r.BiasMA)
	}
}

func TestParseOpticalInfoDashes(t *testing.T) {
	out := "ONT    Rx power     Tx power     OLT Rx ONT    Temperature    Voltage     Current\n" +
		"7      --           --           --            --             --          --\n"
	readings, err := parseTransceivers(out, Default().Config)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readings[7]; ok {
		t.Fatal("row without readings must be skipped")
	}
}

// The fake device changes its prompt like a C-Data OLT in config mode and
// records every command it receives.
func TestFetchONUsReadsOpticalInfoPerPON(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ontInfo, optical := fixture(t, "ont_info_all.txt"), fixture(t, "optical_info.txt")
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
		write("User name: ")
		read()
		write("Password: ")
		read()
		prompt := "OLT-UJI>"
		write("\n" + prompt)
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
			case cmd == "enable":
				prompt = "OLT-UJI#"
			case cmd == "show ont info all":
				out = ontInfo
			case cmd == "config":
				prompt = "OLT-UJI(config)#"
			case cmd == "interface gpon 0/2":
				prompt = "OLT-UJI(config-interface-gpon-0/2)#"
			case cmd == "show ont optical-info 1 all":
				out = optical
			case cmd == "exit" && strings.Contains(prompt, "interface"):
				prompt = "OLT-UJI(config)#"
			case cmd == "exit":
				prompt = "OLT-UJI#"
			default:
				out = "% Unknown command.\n"
			}
			write(cmd + "\n" + out + prompt)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	onus, err := Default().FetchONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "root", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]olt.ONU{}
	for _, n := range onus {
		byID[n.ONUID] = n
	}
	if !near(byID[3].RxPowerDBm, -20.32) || !near(byID[15].VoltageMV, 3300) {
		t.Fatalf("readings not applied: 3=%+v 15=%+v", byID[3].Transceiver, byID[15].Transceiver)
	}
	if byID[1].RxPowerDBm != nil {
		t.Fatal("ONT 1 has no optical row and must stay empty")
	}
	want := []string{"enable", "show ont info all", "config", "interface gpon 0/2", "show ont optical-info 1 all", "exit", "exit"}
	if got := <-served; !reflect.DeepEqual(got, want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
}

func TestParseWANConfig(t *testing.T) {
	out := fixture(t, "wan_config.txt")
	re := regexp.MustCompile(DefaultPPPoEUsernameRe)
	u, ok := parseWANConfig(out, re)
	if !ok {
		t.Fatal("expected ok = true")
	}
	if u != "200000000015@broadband" {
		t.Fatalf("got %q, want %q", u, "200000000015@broadband")
	}
}

func TestParseWANConfigEmpty(t *testing.T) {
	out := "--------------------------------------------------------\n" +
		"  WAN ID                           : 1 \n" +
		"  Connect mode                     : route \n" +
		"  PPPoE username                   : -- \n" +
		"--------------------------------------------------------\n"
	re := regexp.MustCompile(DefaultPPPoEUsernameRe)
	u, ok := parseWANConfig(out, re)
	if !ok {
		t.Fatal("expected ok = true for configured field")
	}
	if u != "" {
		t.Fatalf("got %q, want empty", u)
	}
}

func TestFetchONUsReadsWANConfigPerONU(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ontInfo, wanConfig := fixture(t, "ont_info_all.txt"), fixture(t, "wan_config.txt")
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
		write("User name: ")
		read()
		write("Password: ")
		read()
		prompt := "OLT-UJI>"
		write("\n" + prompt)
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
			case cmd == "enable":
				prompt = "OLT-UJI#"
			case cmd == "show ont info all":
				out = ontInfo
			case cmd == "config":
				prompt = "OLT-UJI(config)#"
			case cmd == "interface gpon 0/2":
				prompt = "OLT-UJI(config-interface-gpon-0/2)#"
			case strings.HasPrefix(cmd, "show ont wan config 1 "):
				if cmd == "show ont wan config 1 1" {
					out = wanConfig
				} else {
					out = "  PPPoE username                   : --\n"
				}
			case cmd == "exit" && strings.Contains(prompt, "interface"):
				prompt = "OLT-UJI(config)#"
			case cmd == "exit":
				prompt = "OLT-UJI#"
			default:
				out = "% Unknown command.\n"
			}
			write(cmd + "\n" + out + prompt)
		}
	}()

	driver, err := NewDriver(Input{
		NeedEnable:   true,
		CmdONUConfig: DefaultCmdONUConfig,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	onus, err := driver.FetchONUs(ctx, olt.Target{Addr: ln.Addr().String(), Username: "root", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]olt.ONU{}
	for _, n := range onus {
		byID[n.ONUID] = n
	}
	if byID[1].PPPoEUsername != "200000000015@broadband" {
		t.Fatalf("ONT 1 PPPoE = %q, want %q", byID[1].PPPoEUsername, "200000000015@broadband")
	}
	if !byID[1].ConfigRead || !byID[2].ConfigRead {
		t.Fatalf("ConfigRead must be true: 1=%v 2=%v", byID[1].ConfigRead, byID[2].ConfigRead)
	}
	cmds := <-served
	if !strings.Contains(strings.Join(cmds, " "), "show ont wan config 1 1") {
		t.Fatalf("expected show ont wan config in commands: %v", cmds)
	}
}
