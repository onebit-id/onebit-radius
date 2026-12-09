package snmpmon

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	oidSysDescr    = ".1.3.6.1.2.1.1.1.0"
	oidSysObjectID = ".1.3.6.1.2.1.1.2.0"
	oidSysUpTime   = ".1.3.6.1.2.1.1.3.0"
	oidSysName     = ".1.3.6.1.2.1.1.5.0"
	oidSysLocation = ".1.3.6.1.2.1.1.6.0"

	// IF-MIB columns.
	oidIfDescr       = ".1.3.6.1.2.1.2.2.1.2"
	oidIfSpeed       = ".1.3.6.1.2.1.2.2.1.5"
	oidIfAdminStatus = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOperStatus  = ".1.3.6.1.2.1.2.2.1.8"
	oidIfInOctets    = ".1.3.6.1.2.1.2.2.1.10"
	oidIfInErrors    = ".1.3.6.1.2.1.2.2.1.14"
	oidIfOutOctets   = ".1.3.6.1.2.1.2.2.1.16"
	oidIfOutErrors   = ".1.3.6.1.2.1.2.2.1.20"
	oidIfName        = ".1.3.6.1.2.1.31.1.1.1.1"
	oidIfHCInOctets  = ".1.3.6.1.2.1.31.1.1.1.6"
	oidIfHCOutOctets = ".1.3.6.1.2.1.31.1.1.1.10"
	oidIfHighSpeed   = ".1.3.6.1.2.1.31.1.1.1.15"
	oidIfAlias       = ".1.3.6.1.2.1.31.1.1.1.18"
)

// Sample is one raw reading from a device.
type Sample struct {
	SysName, SysDescr, SysObjectID, SysLocation string
	UptimeTicks                                 uint32 // hundredths of a second
	Interfaces                                  []InterfaceSample
}

type InterfaceSample struct {
	Index               int
	Name, Alias         string
	Admin, Oper         string
	SpeedMbps           *int64
	InOctets, OutOctets *uint64
	HighCapacity        bool // octet counters are 64-bit
	InErrors, OutErrors *int64
}

// Collector reads one device.
type Collector interface {
	Collect(ctx context.Context, ip, community string) (Sample, error)
}

// GoSNMP collects with SNMP v2c.
type GoSNMP struct{}

func (GoSNMP) Collect(ctx context.Context, ip, community string) (Sample, error) {
	client := &gosnmp.GoSNMP{
		Target:             ip,
		Port:               161,
		Community:          community,
		Version:            gosnmp.Version2c,
		Timeout:            5 * time.Second,
		Retries:            1,
		MaxRepetitions:     25,
		ExponentialTimeout: false,
		Context:            ctx,
	}
	if err := client.Connect(); err != nil {
		return Sample{}, fmt.Errorf("gagal membuka koneksi SNMP: %w", err)
	}
	defer client.Conn.Close()

	system, err := client.Get([]string{oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysName, oidSysLocation})
	if err != nil {
		return Sample{}, fmt.Errorf("perangkat tidak menjawab SNMP (periksa community, ACL, dan port UDP 161): %w", err)
	}
	var sample Sample
	for _, v := range system.Variables {
		switch v.Name {
		case oidSysDescr:
			sample.SysDescr = pduString(v)
		case oidSysObjectID:
			sample.SysObjectID = pduString(v)
		case oidSysName:
			sample.SysName = pduString(v)
		case oidSysLocation:
			sample.SysLocation = pduString(v)
		case oidSysUpTime:
			sample.UptimeTicks = uint32(gosnmp.ToBigInt(v.Value).Uint64())
		}
	}

	byIndex := map[int]*InterfaceSample{}
	var order []int
	get := func(i int) *InterfaceSample {
		n := byIndex[i]
		if n == nil {
			n = &InterfaceSample{Index: i}
			byIndex[i] = n
			order = append(order, i)
		}
		return n
	}
	// A device without ifXTable answers these with no rows, which is not an error.
	for _, column := range []struct {
		oid string
		set func(*InterfaceSample, gosnmp.SnmpPDU)
	}{
		{oidIfDescr, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.Name = pduString(v) }},
		{oidIfAdminStatus, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.Admin = adminStatus(pduInt(v)) }},
		{oidIfOperStatus, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.Oper = operStatus(pduInt(v)) }},
		{oidIfSpeed, func(n *InterfaceSample, v gosnmp.SnmpPDU) {
			if n.SpeedMbps == nil {
				if mbps := pduInt(v) / 1_000_000; mbps > 0 {
					n.SpeedMbps = &mbps
				}
			}
		}},
		{oidIfInOctets, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.InOctets = pduUint(v) }},
		{oidIfOutOctets, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.OutOctets = pduUint(v) }},
		{oidIfInErrors, func(n *InterfaceSample, v gosnmp.SnmpPDU) { c := pduInt(v); n.InErrors = &c }},
		{oidIfOutErrors, func(n *InterfaceSample, v gosnmp.SnmpPDU) { c := pduInt(v); n.OutErrors = &c }},
		{oidIfName, func(n *InterfaceSample, v gosnmp.SnmpPDU) {
			if name := pduString(v); name != "" {
				n.Name = name
			}
		}},
		{oidIfAlias, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.Alias = pduString(v) }},
		{oidIfHighSpeed, func(n *InterfaceSample, v gosnmp.SnmpPDU) {
			if mbps := pduInt(v); mbps > 0 {
				n.SpeedMbps = &mbps
			}
		}},
		{oidIfHCInOctets, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.InOctets = pduUint(v); n.HighCapacity = true }},
		{oidIfHCOutOctets, func(n *InterfaceSample, v gosnmp.SnmpPDU) { n.OutOctets = pduUint(v); n.HighCapacity = true }},
	} {
		pdus, err := client.BulkWalkAll(column.oid)
		if err != nil {
			return Sample{}, fmt.Errorf("gagal membaca interface: %w", err)
		}
		for _, v := range pdus {
			if i, ok := lastArc(v.Name); ok {
				column.set(get(i), v)
			}
		}
	}
	for _, i := range order {
		sample.Interfaces = append(sample.Interfaces, *byIndex[i])
	}
	return sample, nil
}

func lastArc(oid string) (int, bool) {
	i, err := strconv.Atoi(oid[strings.LastIndex(oid, ".")+1:])
	return i, err == nil
}

// pduString returns text that PostgreSQL accepts: device strings may hold NUL
// bytes or invalid UTF-8.
func pduString(v gosnmp.SnmpPDU) string {
	switch value := v.Value.(type) {
	case []byte:
		return cleanText(string(value))
	case string:
		return cleanText(value)
	default:
		return ""
	}
}

func cleanText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", ""))
}

func pduInt(v gosnmp.SnmpPDU) int64 { return gosnmp.ToBigInt(v.Value).Int64() }

func pduUint(v gosnmp.SnmpPDU) *uint64 {
	u := gosnmp.ToBigInt(v.Value).Uint64()
	return &u
}

func adminStatus(code int64) string {
	switch code {
	case 1:
		return "up"
	case 2:
		return "down"
	case 3:
		return "testing"
	default:
		return "unknown"
	}
}

func operStatus(code int64) string {
	switch code {
	case 1:
		return "up"
	case 2:
		return "down"
	case 3:
		return "testing"
	case 5:
		return "dormant"
	case 6:
		return "notPresent"
	case 7:
		return "lowerLayerDown"
	default:
		return "unknown"
	}
}
