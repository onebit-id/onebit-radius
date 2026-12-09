// Package poller reads ONU state from OLTs, on a schedule and on demand. It is
// the only place that opens polling sessions, and holds at most two per OLT
// (OLTs allow few concurrent VTY sessions): one for status, and one for the
// slower details (optical readings, ONU config) of drivers that split them.
package poller

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"radius/backend/internal/olt"
	"radius/backend/internal/olt/raisecom"
	"radius/backend/internal/olt/vendortpl"
	"radius/backend/internal/secret"
	"radius/backend/internal/store"
)

const (
	pollTimeout  = 6 * time.Minute
	tickInterval = 15 * time.Second
	// DefaultConcurrency is how many OLTs are polled at once unless
	// SetConcurrency says otherwise. Polls wait on telnet, not CPU.
	DefaultConcurrency = 5
	// Newly added OLTs, and ones overdue after a restart, start within this
	// window instead of all connecting at the same moment.
	startupSpread = time.Minute

	// DefaultDetailInterval is how often optical readings and ONU config are
	// read, unless SetDetailSchedule says otherwise.
	DefaultDetailInterval = 30 * time.Minute
	// detailTimeout bounds one detail poll; the optical table alone takes over
	// seven minutes on an OLT with ~2800 ONUs.
	detailTimeout = 20 * time.Minute
	// detailStartupSpread spreads the first detail polls after a start.
	detailStartupSpread = 5 * time.Minute
	// configBudget is how many ONU configs one detail poll reads, one command
	// each. ONUs not yet read come first, then the least recently read.
	configBudget = 300
)

// ErrBusy means a poll of this OLT is already running.
var ErrBusy = errors.New("polling OLT ini sedang berjalan")

// DeviceError is a poll failure that was recorded on the OLT, as opposed to an
// internal error. Its message is safe to show to users.
type DeviceError struct{ Err error }

func (e *DeviceError) Error() string { return e.Err.Error() }
func (e *DeviceError) Unwrap() error { return e.Err }

// Store is the persistence the poller needs.
type Store interface {
	ListOLTs(ctx context.Context) ([]store.OLT, error)
	GetOLT(ctx context.Context, id int64) (store.OLT, error)
	RecordPollFailure(ctx context.Context, oltID int64, at time.Time, msg string) error
	ReplaceONUs(ctx context.Context, oltID int64, at time.Time, onus []olt.ONU) error
}

type Poller struct {
	store    Store
	box      *secret.Box
	drivers  map[string]olt.Driver
	min, max time.Duration
	limit    int            // OLTs polled at once
	location *time.Location // time zone of OLT clocks
	now      func() time.Time

	mu      sync.Mutex
	running map[int64]time.Time // when each running poll or delete started
	next    map[int64]time.Time
	wg      sync.WaitGroup
	base    context.Context // Run's context, for polls started by Start

	detailEvery   time.Duration
	detailLimit   int                 // detail polls at once
	detailRunning map[int64]time.Time // when each running detail poll started
	detailNext    map[int64]time.Time

	// pubMu orders writes of the polling state, so the last one written is
	// always the newest state.
	pubMu sync.Mutex
	wake  chan struct{}
}

// stateStore records the polling state for the API, which runs in another
// process and cannot ask the poller.
type stateStore interface {
	SetPollState(ctx context.Context, oltID int64, pollingSince, nextPollAt *time.Time) error
	ClearPollingSince(ctx context.Context) error
}

// requestStore holds "poll now" requests left by the API.
type requestStore interface {
	TakePollRequests(ctx context.Context) ([]int64, error)
}

func New(st Store, box *secret.Box, drivers map[string]olt.Driver, min, max time.Duration, location *time.Location) *Poller {
	return &Poller{
		store: st, box: box, drivers: drivers, min: min, max: max, limit: DefaultConcurrency, location: location, now: time.Now,
		running: map[int64]time.Time{}, next: map[int64]time.Time{},
		detailEvery: DefaultDetailInterval, detailLimit: DefaultConcurrency,
		detailRunning: map[int64]time.Time{}, detailNext: map[int64]time.Time{},
		wake: make(chan struct{}, 1),
	}
}

// SetDetailSchedule sets how often, and how many OLTs at once, optical
// readings and ONU config are read. Call it before Run.
func (p *Poller) SetDetailSchedule(every time.Duration, concurrency int) {
	if every > 0 {
		p.detailEvery = every
	}
	if concurrency > 0 {
		p.detailLimit = concurrency
	}
}

// SetConcurrency sets how many OLTs are polled at once. Call it before Run.
func (p *Poller) SetConcurrency(n int) {
	if n > 0 {
		p.limit = n
	}
}

// Run polls due OLTs, and those requested with RequestPoll, until ctx is
// cancelled, then waits for running polls.
func (p *Poller) Run(ctx context.Context) {
	p.mu.Lock()
	p.base = ctx
	p.mu.Unlock()
	if ss, ok := p.store.(stateStore); ok {
		// A poll that was running when the worker stopped is not running now.
		if err := ss.ClearPollingSince(ctx); err != nil {
			log.Printf("poller: gagal mereset status polling: %v", err)
		}
	}
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		p.takeRequests(ctx)
		p.dispatch(ctx)
		select {
		case <-ctx.Done():
			p.wg.Wait()
			return
		case <-ticker.C:
		case <-p.wake:
		}
	}
}

// Wake makes Run check for requests now instead of on its next tick.
func (p *Poller) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// takeRequests starts the polls the API asked for. One already running is
// left to finish: its result is as fresh as the one asked for.
func (p *Poller) takeRequests(ctx context.Context) {
	rs, ok := p.store.(requestStore)
	if !ok {
		return
	}
	ids, err := rs.TakePollRequests(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("poller: gagal membaca permintaan polling: %v", err)
		}
		return
	}
	for _, id := range ids {
		if err := p.Start(id); err != nil && !errors.Is(err, ErrBusy) {
			log.Printf("poller: polling manual OLT %d: %v", id, err)
		}
	}
}

// publish writes the OLT's polling state as it stands now. Called after each
// change, without p.mu held.
func (p *Poller) publish(id int64) {
	ss, ok := p.store.(stateStore)
	if !ok {
		return
	}
	p.pubMu.Lock()
	defer p.pubMu.Unlock()
	p.mu.Lock()
	var since, next *time.Time
	if t, ok := p.running[id]; ok {
		since = &t
	}
	if t, ok := p.next[id]; ok {
		next = &t
	}
	p.mu.Unlock()
	// Also written after a shutdown has cancelled Run's context.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := ss.SetPollState(ctx, id, since, next); err != nil {
		log.Printf("poller: gagal menyimpan status polling OLT %d: %v", id, err)
	}
}

// PollingSince reports when the OLT's current poll (or ONU delete, which holds
// the same lock) started, or nil when none is running.
func (p *Poller) PollingSince(id int64) *time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.running[id]; ok {
		return &t
	}
	return nil
}

// NextDetails reports when the OLT's details are next read, if scheduled.
func (p *Poller) NextDetails(id int64) *time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.detailNext[id]; ok {
		return &t
	}
	return nil
}

// NextPoll reports when the OLT is next scheduled, if known.
func (p *Poller) NextPoll(id int64) *time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.next[id]; ok {
		return &t
	}
	return nil
}

// Poll reads the OLT now and replaces its stored snapshot. Failures reading the
// device are recorded on the OLT and returned as *DeviceError.
func (p *Poller) Poll(ctx context.Context, id int64) error {
	if !p.begin(id) {
		return ErrBusy
	}
	defer p.finish(id)
	return p.poll(ctx, id)
}

// Start begins a poll of the OLT in the background and returns at once, so a
// slow device cannot hold an HTTP request past a proxy's timeout. It returns
// ErrBusy when the OLT is already being polled; the outcome is recorded on the
// OLT like any automatic poll. The poll is cancelled when Run stops.
func (p *Poller) Start(id int64) error {
	if !p.begin(id) {
		return ErrBusy
	}
	p.mu.Lock()
	ctx := p.base
	if _, busy := p.detailRunning[id]; !busy {
		p.detailNext[id] = p.now() // read the details on the next tick too
	}
	p.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		defer p.finish(id)
		if err := p.poll(ctx, id); err != nil && ctx.Err() == nil {
			log.Printf("poller: polling manual OLT %d gagal: %v", id, err)
		}
	}()
	return nil
}

func (p *Poller) poll(ctx context.Context, id int64) error {
	o, err := p.store.GetOLT(ctx, id)
	if err != nil {
		return err
	}
	snap, err := p.fetch(ctx, o)
	if err != nil {
		// Cancelled by a server shutdown: this says nothing about the OLT.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if rerr := p.store.RecordPollFailure(context.WithoutCancel(ctx), id, p.now(), err.Error()); rerr != nil {
			return fmt.Errorf("menyimpan error polling: %w", rerr)
		}
		return &DeviceError{Err: err}
	}
	onus := snap.ONUs
	for i := range onus {
		if t, err := time.ParseInLocation(olt.DeviceTimeLayout, onus[i].LastDownAt, p.location); err == nil {
			onus[i].ReportedDownAt = &t
		}
	}
	at := p.now()
	if err := p.store.ReplaceONUs(ctx, id, at, onus); err != nil {
		return err
	}
	if snap.IllegalRead {
		if is, ok := p.store.(illegalStore); ok {
			// The ONU snapshot is saved; a failure here only leaves the
			// previous illegal list in place.
			if err := is.ReplaceIllegalONUs(ctx, id, at, snap.Illegal); err != nil {
				log.Printf("poller: gagal menyimpan ONU ilegal OLT %d: %v", id, err)
			}
		}
	}
	if snap.DeviceClock != nil {
		if cs, ok := p.store.(clockStore); ok {
			// Positive skew: the OLT clock is ahead of the server.
			skew := int64(snap.DeviceClock.Sub(at).Round(time.Second).Seconds())
			if err := cs.SetOLTClock(ctx, id, at, skew); err != nil {
				log.Printf("poller: gagal menyimpan jam OLT %d: %v", id, err)
			}
		}
	}
	return nil
}

// illegalStore is the optional persistence for unregistered ONUs.
type illegalStore interface {
	ReplaceIllegalONUs(ctx context.Context, oltID int64, at time.Time, list []olt.IllegalONU) error
}

// clockStore records how far an OLT's clock is from the server's.
type clockStore interface {
	SetOLTClock(ctx context.Context, oltID int64, at time.Time, skewSeconds int64) error
}

func (p *Poller) resolveDriver(ctx context.Context, vendor string) olt.Driver {
	if d := p.drivers[vendor]; d != nil {
		if _, isRaisecom := d.(raisecom.Driver); !isRaisecom {
			return d
		}
	}
	if ts, ok := p.store.(interface {
		GetOLTTemplateBySlug(context.Context, string) (store.OLTTemplate, error)
	}); ok {
		if tpl, err := ts.GetOLTTemplateBySlug(ctx, vendor); err == nil {
			if d, err := vendortpl.Build(tpl); err == nil {
				return d
			}
		}
	}
	return p.drivers[vendor]
}

func (p *Poller) fetch(ctx context.Context, o store.OLT) (olt.Snapshot, error) {
	driver := p.resolveDriver(ctx, o.Vendor)
	if driver == nil {
		return olt.Snapshot{}, fmt.Errorf("driver vendor tidak tersedia: %s", o.Vendor)
	}
	target, err := p.target(o)
	if err != nil {
		return olt.Snapshot{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()
	if df, ok := driver.(olt.DetailFetcher); ok && p.detailStore() != nil {
		return df.FetchStatus(ctx, target)
	}
	if sf, ok := driver.(olt.SnapshotFetcher); ok {
		return sf.FetchSnapshot(ctx, target)
	}
	onus, err := driver.FetchONUs(ctx, target)
	return olt.Snapshot{ONUs: onus}, err
}

func (p *Poller) target(o store.OLT) (olt.Target, error) {
	password, err := p.box.Open(o.PasswordEnc)
	if err != nil {
		return olt.Target{}, err
	}
	return olt.Target{
		Addr:     net.JoinHostPort(o.IP, strconv.Itoa(o.TelnetPort)),
		Username: o.Username,
		Password: password,
	}, nil
}

// ErrDeleteUnsupported means the OLT's driver cannot remove ONUs.
var ErrDeleteUnsupported = errors.New("vendor OLT ini belum mendukung hapus ONU")

// DeleteResult is the device's answer per ONU, and whether the stored snapshot
// could be refreshed afterwards. Without a refresh, the snapshot still lists the
// deleted ONUs until the next successful poll.
type DeleteResult struct {
	Outcomes   []olt.DeleteOutcome
	RefreshErr error
}

// CanDelete reports whether the vendor's driver can remove ONUs.
func (p *Poller) CanDelete(ctx context.Context, vendor string) bool {
	_, ok := p.resolveDriver(ctx, vendor).(olt.Deleter)
	return ok
}

// DeleteONUs removes offline ONUs from the OLT, then polls it so the stored
// snapshot shows the result. It holds the same lock as polling, so it never
// shares the device with a poll.
func (p *Poller) DeleteONUs(ctx context.Context, id int64, refs []olt.ONURef) (DeleteResult, error) {
	if !p.begin(id) {
		return DeleteResult{}, ErrBusy
	}
	defer p.finish(id)
	o, err := p.store.GetOLT(ctx, id)
	if err != nil {
		return DeleteResult{}, err
	}
	deleter, ok := p.resolveDriver(ctx, o.Vendor).(olt.Deleter)
	if !ok {
		return DeleteResult{}, ErrDeleteUnsupported
	}
	target, err := p.target(o)
	if err != nil {
		return DeleteResult{}, err
	}
	dctx, cancel := context.WithTimeout(ctx, pollTimeout)
	outcomes, err := deleter.DeleteOfflineONUs(dctx, target, refs)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return DeleteResult{}, ctx.Err()
		}
		return DeleteResult{}, &DeviceError{Err: err}
	}
	return DeleteResult{Outcomes: outcomes, RefreshErr: p.poll(ctx, id)}, nil
}

// dispatch starts a poll for every due OLT, up to p.limit at a time. OLTs
// over the limit stay due and are picked up on a later tick.
func (p *Poller) dispatch(ctx context.Context) {
	olts, err := p.store.ListOLTs(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("poller: gagal membaca daftar OLT: %v", err)
		}
		return
	}
	now := p.now()
	var scheduled []int64
	defer func() { // runs after the unlock below
		for _, id := range scheduled {
			p.publish(id)
		}
	}()
	p.mu.Lock()
	defer p.mu.Unlock()

	known := make(map[int64]bool, len(olts))
	for _, o := range olts {
		known[o.ID] = true
		if _, ok := p.next[o.ID]; !ok {
			p.next[o.ID] = p.firstDue(o, now)
			scheduled = append(scheduled, o.ID)
		}
	}
	for id := range p.next {
		if !known[id] {
			delete(p.next, id)
		}
	}
	p.dispatchDetails(ctx, olts, now)
	active := len(p.running)
	for _, o := range olts {
		if active >= p.limit {
			return
		}
		if _, busy := p.running[o.ID]; busy || now.Before(p.next[o.ID]) {
			continue
		}
		p.running[o.ID] = now
		active++
		p.wg.Add(1)
		go func(o store.OLT) {
			defer p.wg.Done()
			defer p.finish(o.ID)
			p.publish(o.ID)
			if err := p.poll(ctx, o.ID); err != nil {
				if ctx.Err() == nil {
					log.Printf("poller: OLT %q gagal: %v", o.Name, err)
				}
			}
		}(o)
	}
}

func (p *Poller) firstDue(o store.OLT, now time.Time) time.Time {
	if o.LastPolledAt != nil {
		if due := o.LastPolledAt.Add(p.interval()); due.After(now) {
			return due
		}
	}
	return now.Add(rand.N(startupSpread))
}

func (p *Poller) interval() time.Duration {
	return p.min + rand.N(p.max-p.min+1)
}

func (p *Poller) begin(id int64) bool {
	p.mu.Lock()
	if _, busy := p.running[id]; busy {
		p.mu.Unlock()
		return false
	}
	p.running[id] = p.now()
	p.mu.Unlock()
	p.publish(id)
	return true
}

// finish schedules the next run from now, so a manual poll also pushes back the
// automatic one.
func (p *Poller) finish(id int64) {
	p.mu.Lock()
	delete(p.running, id)
	p.next[id] = p.now().Add(p.interval())
	p.mu.Unlock()
	p.publish(id)
}

// detailStore is the persistence for detail polls.
type detailStore interface {
	ListSnapshotONUs(ctx context.Context, oltID int64) ([]olt.ONU, error)
	UpdateONUDetails(ctx context.Context, oltID int64, at time.Time, onus []olt.ONU) error
}

func (p *Poller) detailStore() detailStore {
	ds, _ := p.store.(detailStore)
	return ds
}

// dispatchDetails starts a detail poll for every due OLT, up to detailLimit at
// a time. Called with p.mu held.
func (p *Poller) dispatchDetails(ctx context.Context, olts []store.OLT, now time.Time) {
	if p.detailStore() == nil {
		return
	}
	known := make(map[int64]bool, len(olts))
	for _, o := range olts {
		known[o.ID] = true
	}
	for id := range p.detailNext {
		if !known[id] {
			delete(p.detailNext, id)
		}
	}
	active := len(p.detailRunning)
	for _, o := range olts {
		if active >= p.detailLimit {
			return
		}
		if _, busy := p.detailRunning[o.ID]; busy {
			continue
		}
		due, ok := p.detailNext[o.ID]
		if !ok {
			due = now.Add(rand.N(detailStartupSpread))
			p.detailNext[o.ID] = due
		}
		if now.Before(due) {
			continue
		}
		p.detailRunning[o.ID] = now
		active++
		p.wg.Add(1)
		go func(o store.OLT) {
			defer p.wg.Done()
			defer p.finishDetails(o.ID)
			if err := p.pollDetails(ctx, o); err != nil && ctx.Err() == nil {
				log.Printf("poller: detail OLT %q: %v", o.Name, err)
			}
		}(o)
	}
}

func (p *Poller) finishDetails(id int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.detailRunning, id)
	p.detailNext[id] = p.now().Add(p.detailEvery)
}

// pollDetails reads optical readings and some ONU configs for the ONUs in the
// stored snapshot, and saves what it read even when cut short.
func (p *Poller) pollDetails(ctx context.Context, o store.OLT) error {
	df, ok := p.resolveDriver(ctx, o.Vendor).(olt.DetailFetcher)
	if !ok {
		return nil
	}
	ds := p.detailStore()
	onus, err := ds.ListSnapshotONUs(ctx, o.ID)
	if err != nil || len(onus) == 0 {
		return err // no snapshot yet: the status poll comes first
	}
	target, err := p.target(o)
	if err != nil {
		return err
	}
	which := pickConfigs(onus)
	dctx, cancel := context.WithTimeout(ctx, detailTimeout)
	started := p.now()
	fetchErr := df.FetchDetails(dctx, target, olt.DetailRequest{ONUs: onus, ReadConfig: which})
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := ds.UpdateONUDetails(ctx, o.ID, p.now(), onus); err != nil {
		return fmt.Errorf("menyimpan: %w", err)
	}
	if fetchErr != nil {
		return fmt.Errorf("terbaca sebagian setelah %v: %w", p.now().Sub(started).Round(time.Second), fetchErr)
	}
	return nil
}

// pickConfigs chooses up to configBudget ONUs whose config to read: those
// never read (or whose serial changed, which clears the mark), then the least
// recently read. The marks are stored with the ONUs, so a restart continues
// the round instead of starting over.
func pickConfigs(onus []olt.ONU) []int {
	order := make([]int, len(onus))
	for i := range order {
		order[i] = i
	}
	readAt := func(i int) time.Time {
		if t := onus[i].ConfigReadAt; t != nil {
			return *t
		}
		return time.Time{} // never read: first
	}
	slices.SortStableFunc(order, func(a, b int) int { return readAt(a).Compare(readAt(b)) })
	return order[:min(configBudget, len(order))]
}

// ErrActivateUnsupported means the OLT's driver cannot register ONUs.
var ErrActivateUnsupported = errors.New("vendor OLT ini belum mendukung aktivasi ONU")

// ActivateResult is the device's answer, and whether the stored snapshot could
// be refreshed afterwards (which also drops the ONU from the illegal list).
type ActivateResult struct {
	olt.ActivateResult
	RefreshErr error
}

// ActivateONU registers an ONU on the OLT, then polls it. Like DeleteONUs it
// holds the polling lock, so it never shares the device with a poll.
func (p *Poller) ActivateONU(ctx context.Context, id int64, req olt.ActivateRequest) (ActivateResult, error) {
	if !p.begin(id) {
		return ActivateResult{}, ErrBusy
	}
	defer p.finish(id)
	o, err := p.store.GetOLT(ctx, id)
	if err != nil {
		return ActivateResult{}, err
	}
	activator, ok := p.resolveDriver(ctx, o.Vendor).(olt.Activator)
	if !ok {
		return ActivateResult{}, ErrActivateUnsupported
	}
	target, err := p.target(o)
	if err != nil {
		return ActivateResult{}, err
	}
	actx, cancel := context.WithTimeout(ctx, pollTimeout)
	res, err := activator.ActivateONU(actx, target, req)
	cancel()
	out := ActivateResult{ActivateResult: res}
	if res.ONUID > 0 {
		// Created, even if a later command failed: show it in the snapshot.
		out.RefreshErr = p.poll(ctx, id)
	}
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, &DeviceError{Err: err}
	}
	return out, nil
}

// ErrProfilesUnsupported means the OLT's driver cannot list ONU profiles.
var ErrProfilesUnsupported = errors.New("vendor OLT ini belum mendukung baca profil ONU")

// profileStore is the persistence for ONU profiles read from OLTs.
type profileStore interface {
	ReplaceOLTProfiles(ctx context.Context, oltID int64, at time.Time, list []olt.Profile) error
	RecordProfileSyncFailure(ctx context.Context, oltID int64, msg string) error
	SetProfileSyncing(ctx context.Context, oltID int64, since *time.Time) error
}

// SyncProfiles reads the OLT's ONU line and service profiles and stores them.
// It reads the whole running config, so it runs only when asked, holding the
// polling lock like a poll. A failure is recorded and the stored list kept.
func (p *Poller) SyncProfiles(ctx context.Context, id int64) error {
	ps, ok := p.store.(profileStore)
	if !ok {
		return ErrProfilesUnsupported
	}
	if !p.begin(id) {
		return ErrBusy
	}
	defer p.finish(id)
	now := p.now()
	_ = ps.SetProfileSyncing(ctx, id, &now)
	defer ps.SetProfileSyncing(context.WithoutCancel(ctx), id, nil)

	err := func() error {
		o, err := p.store.GetOLT(ctx, id)
		if err != nil {
			return err
		}
		reader, ok := p.resolveDriver(ctx, o.Vendor).(olt.ProfileReader)
		if !ok {
			return ErrProfilesUnsupported
		}
		target, err := p.target(o)
		if err != nil {
			return err
		}
		rctx, cancel := context.WithTimeout(ctx, pollTimeout)
		defer cancel()
		list, err := reader.ReadProfiles(rctx, target)
		if err != nil {
			return err
		}
		return ps.ReplaceOLTProfiles(ctx, id, p.now(), list)
	}()
	if err != nil && ctx.Err() == nil {
		if rerr := ps.RecordProfileSyncFailure(ctx, id, err.Error()); rerr != nil {
			log.Printf("poller: gagal menyimpan error baca profil OLT %d: %v", id, rerr)
		}
	}
	return err
}
