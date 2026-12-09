package raisecom

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"radius/backend/internal/olt"
)

// cmdRunningConfig lists the profiles, in blocks such as:
//
//	gpon-onu-line-profile 245
//	name ACS-24ION
//	create tcont 1 dba-profile 24
//	gem 1 mapping 1 vlan 24
//	quit
//	gpon-onu-service-profile 24
//	name S-24ION
//	iphost 1 mode pppoe
//	iphost 1 native vlan 24
//	iphost 1 service mode route nat enable cos 5 portlist 1,2,3,4 ssidlist 1
//	quit
const cmdRunningConfig = "show running-config"

var (
	profileStartRe = regexp.MustCompile(`^gpon-onu-(line|service)-profile\s+(\d+)\s*$`)
	profileNameRe  = regexp.MustCompile(`^name\s+(.+?)\s*$`)
	gemVLANRe      = regexp.MustCompile(`^gem\s+\d+\s+mapping\s+\d+\s+vlan\s+(\d+)`)
	iphostRe       = regexp.MustCompile(`^iphost\s+(\d+)\s+(.*)$`)
	nativeVLANRe   = regexp.MustCompile(`^native\s+vlan\s+(\d+)`)
	tr069Re        = regexp.MustCompile(`\btr-069-profile\b`)
)

// ReadProfiles reads the running config and returns the ONU line and
// service profiles in it.
func (d Driver) ReadProfiles(ctx context.Context, t olt.Target) ([]olt.Profile, error) {
	s, _, err := d.open(ctx, t)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	out, err := s.Run(cmdRunningConfig)
	if err != nil {
		return nil, err
	}
	return parseProfiles(out)
}

// parseProfiles reads the profile blocks of a running config. A config with
// no profile at all is an error, so a refused or truncated output never
// replaces the stored list with an empty one.
func parseProfiles(out string) ([]olt.Profile, error) {
	var list []olt.Profile
	var cur *olt.Profile
	var block []string
	hosts := map[int]*olt.IPHost{}
	flush := func() {
		if cur == nil {
			return
		}
		cur.Config = strings.Join(block, "\n")
		idx := make([]int, 0, len(hosts))
		for i := range hosts {
			idx = append(idx, i)
		}
		sort.Ints(idx)
		for _, i := range idx {
			cur.IPHosts = append(cur.IPHosts, *hosts[i])
		}
		if cur.VLANs == nil {
			cur.VLANs = []int{}
		}
		if cur.IPHosts == nil {
			cur.IPHosts = []olt.IPHost{}
		}
		list = append(list, *cur)
		cur, block, hosts = nil, nil, map[int]*olt.IPHost{}
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if m := profileStartRe.FindStringSubmatch(line); m != nil {
			flush()
			id, _ := strconv.Atoi(m[2])
			kind := olt.ProfileLine
			if m[1] == "service" {
				kind = olt.ProfileService
			}
			cur = &olt.Profile{Kind: kind, ID: id}
			block = []string{line}
			continue
		}
		if cur == nil {
			continue
		}
		if line == "quit" || line == "exit" || line == "!" || strings.HasPrefix(line, "!command") {
			flush()
			continue
		}
		if line == "" {
			continue
		}
		block = append(block, line)
		if m := profileNameRe.FindStringSubmatch(line); m != nil {
			cur.Name = m[1]
			continue
		}
		if m := gemVLANRe.FindStringSubmatch(line); m != nil {
			v, _ := strconv.Atoi(m[1])
			if !containsInt(cur.VLANs, v) {
				cur.VLANs = append(cur.VLANs, v)
			}
			continue
		}
		if tr069Re.MatchString(line) {
			cur.TR069 = true
		}
		if m := iphostRe.FindStringSubmatch(line); m != nil && cur.Kind == olt.ProfileService {
			i, _ := strconv.Atoi(m[1])
			h := hosts[i]
			if h == nil {
				h = &olt.IPHost{Index: i}
				hosts[i] = h
			}
			rest := m[2]
			switch {
			case strings.HasPrefix(rest, "mode "):
				h.Mode = strings.ToLower(strings.Fields(rest)[1])
			case nativeVLANRe.MatchString(rest):
				h.VLAN, _ = strconv.Atoi(nativeVLANRe.FindStringSubmatch(rest)[1])
			case strings.HasPrefix(rest, "service mode "):
				h.Route = strings.HasPrefix(strings.TrimPrefix(rest, "service mode "), "route")
			case strings.HasPrefix(rest, "service "):
				h.Service = strings.TrimSpace(strings.TrimPrefix(rest, "service "))
			}
		}
	}
	flush()
	if len(list) == 0 {
		return nil, fmt.Errorf("tidak ada gpon-onu-line-profile atau gpon-onu-service-profile di %q: %s", cmdRunningConfig, snippet(out))
	}
	return list, nil
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

var _ olt.ProfileReader = Driver{}
