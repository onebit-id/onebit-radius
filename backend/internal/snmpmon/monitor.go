// Package snmpmon checks OLTs over SNMP on a schedule. It runs separately from
// the telnet poller: reads are light, and traffic rates need frequent samples.
package snmpmon

import (
	"context"
	"errors"
	"log"
	"math/rand/v2"
	"regexp"
	"strconv"
	"sync"
	"time"

	"radius/backend/internal/secret"
	"radius/backend/internal/store"
)

const (
	tickInterval  = 5 * time.Second
	checkTimeout  = 50 * time.Second
	maxConcurrent = 10
	startupSpread = 30 * time.Second
	counter32Wrap = 1 << 32
)

// logicalNameRe matches interfaces with no physical port of their own. Names not
// listed here count as physical, so an unknown type stays visible when down.
var logicalNameRe = regexp.MustCompile(`(?i)^(?:port-channel|eth-trunk|gem-port|service-port|vlan|loopback|lo|null)[\s\d/:.]*$`)

// Store is the persistence the monitor needs.
type Store interface {
	ListOLTs(ctx context.Context) ([]store.OLT, error)
	SaveSNMPReading(ctx context.Context, oltID int64, at time.Time, r store.SNMPReading) error
	RecordSNMPFailure(ctx context.Context, oltID int64, at time.Time, msg string) error
}

type counters struct {
	in, out *uint64
	hc      bool
}

type previousSample struct {
	at       time.Time
	uptime   uint32
	counters map[int]counters
}

type Monitor struct {
	store     Store
	box       *secret.Box
	collector Collector
	interval  time.Duration
	now       func() time.Time

	mu       sync.Mutex
	running  map[int64]bool
	next     map[int64]time.Time
	previous map[int64]previousSample
	wg       sync.WaitGroup
}

func New(st Store, box *secret.Box, collector Collector, interval time.Duration) *Monitor {
	return &Monitor{
		store: st, box: box, collector: collector, interval: interval, now: time.Now,
		running: map[int64]bool{}, next: map[int64]time.Time{}, previous: map[int64]previousSample{},
	}
}

// Run checks due OLTs until ctx is cancelled, then waits for running checks.
func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		m.dispatch(ctx)
		select {
		case <-ctx.Done():
			m.wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (m *Monitor) dispatch(ctx context.Context) {
	olts, err := m.store.ListOLTs(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("snmp: gagal membaca daftar OLT: %v", err)
		}
		return
	}
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()

	known := make(map[int64]bool, len(olts))
	for _, o := range olts {
		if len(o.SNMPCommunityEnc) > 0 {
			known[o.ID] = true
		}
	}
	for id := range m.next {
		if !known[id] {
			delete(m.next, id)
			delete(m.previous, id)
		}
	}
	for _, o := range olts {
		if !known[o.ID] || m.running[o.ID] {
			continue
		}
		due, seen := m.next[o.ID]
		if !seen {
			m.next[o.ID] = now.Add(rand.N(startupSpread))
			continue
		}
		if now.Before(due) || len(m.running) >= maxConcurrent {
			continue
		}
		m.running[o.ID] = true
		m.wg.Add(1)
		go func(o store.OLT) {
			defer m.wg.Done()
			m.check(ctx, o)
			m.mu.Lock()
			defer m.mu.Unlock()
			delete(m.running, o.ID)
			m.next[o.ID] = m.now().Add(m.interval)
		}(o)
	}
}

func (m *Monitor) check(ctx context.Context, o store.OLT) {
	community, err := m.box.Open(o.SNMPCommunityEnc)
	if err != nil {
		m.fail(ctx, o, err)
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	sample, err := m.collector.Collect(checkCtx, o.IP, community)
	if err != nil {
		if ctx.Err() == nil {
			m.fail(ctx, o, err)
		}
		return
	}
	at := m.now()
	m.mu.Lock()
	previous, hasPrevious := m.previous[o.ID]
	m.mu.Unlock()
	reading := buildReading(sample, previous, hasPrevious, at)
	if err := m.store.SaveSNMPReading(ctx, o.ID, at, reading); err != nil {
		if ctx.Err() == nil {
			log.Printf("snmp: OLT %q: gagal menyimpan: %v", o.Name, err)
			m.fail(ctx, o, errors.New("data SNMP terbaca, tetapi gagal disimpan; lihat log server"))
		}
		return
	}
	m.mu.Lock()
	m.previous[o.ID] = snapshot(sample, at)
	m.mu.Unlock()
}

func (m *Monitor) fail(ctx context.Context, o store.OLT, cause error) {
	// A gap in samples would average traffic over too long a period.
	m.mu.Lock()
	delete(m.previous, o.ID)
	m.mu.Unlock()
	if err := m.store.RecordSNMPFailure(ctx, o.ID, m.now(), cause.Error()); err != nil && ctx.Err() == nil {
		log.Printf("snmp: OLT %q: gagal menyimpan error: %v", o.Name, err)
	}
}

func snapshot(s Sample, at time.Time) previousSample {
	c := make(map[int]counters, len(s.Interfaces))
	for _, n := range s.Interfaces {
		c[n.Index] = counters{in: n.InOctets, out: n.OutOctets, hc: n.HighCapacity}
	}
	return previousSample{at: at, uptime: s.UptimeTicks, counters: c}
}

func buildReading(s Sample, prev previousSample, hasPrev bool, at time.Time) store.SNMPReading {
	reading := store.SNMPReading{
		SysName:       s.SysName,
		SysDescr:      s.SysDescr,
		SysObjectID:   s.SysObjectID,
		SysLocation:   s.SysLocation,
		UptimeSeconds: int64(s.UptimeTicks) / 100,
		Interfaces:    make([]store.SNMPInterface, 0, len(s.Interfaces)),
	}
	elapsed := at.Sub(prev.at).Seconds()
	// After a device restart the counters start over, so old values mean nothing.
	usable := hasPrev && elapsed > 0 && s.UptimeTicks >= prev.uptime
	for _, n := range s.Interfaces {
		out := store.SNMPInterface{
			Index: n.Index, Name: n.Name, Alias: n.Alias, AdminStatus: n.Admin, OperStatus: n.Oper,
			SpeedMbps: n.SpeedMbps, InErrors: n.InErrors, OutErrors: n.OutErrors,
			Logical: logicalNameRe.MatchString(n.Name),
		}
		if out.Name == "" {
			out.Name = "ifIndex " + strconv.Itoa(n.Index)
		}
		if out.AdminStatus == "" {
			out.AdminStatus = "unknown"
		}
		if out.OperStatus == "" {
			out.OperStatus = "unknown"
		}
		if before, ok := prev.counters[n.Index]; usable && ok && before.hc == n.HighCapacity {
			out.InBps = rate(before.in, n.InOctets, n.HighCapacity, elapsed)
			out.OutBps = rate(before.out, n.OutOctets, n.HighCapacity, elapsed)
		}
		reading.Interfaces = append(reading.Interfaces, out)
	}
	return reading
}

// rate returns bits per second between two octet counters. A smaller 32-bit
// value means the counter wrapped. A 64-bit counter cannot wrap in practice, so
// a smaller value means it was reset and no rate is known.
func rate(before, after *uint64, highCapacity bool, seconds float64) *float64 {
	if before == nil || after == nil {
		return nil
	}
	var delta uint64
	switch {
	case *after >= *before:
		delta = *after - *before
	case highCapacity:
		return nil
	default:
		delta = *after + counter32Wrap - *before
	}
	bps := float64(delta) * 8 / seconds
	return &bps
}
