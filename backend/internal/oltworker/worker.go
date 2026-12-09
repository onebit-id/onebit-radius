package oltworker

import (
	"context"
	"errors"
	"log"
	"time"

	"radius/backend/internal/olt"
	"radius/backend/internal/poller"
	"radius/backend/internal/secret"
	"radius/backend/internal/store"
)

type Worker struct {
	Store       *store.Store
	Box         *secret.Box
	Poller      *poller.Poller
	activateCh  chan struct{}
	profileCh   chan struct{}
	cleanupCh   chan struct{}
}

func New(st *store.Store, box *secret.Box, p *poller.Poller) *Worker {
	return &Worker{
		Store:      st,
		Box:        box,
		Poller:     p,
		activateCh: make(chan struct{}, 1),
		profileCh:  make(chan struct{}, 1),
		cleanupCh:  make(chan struct{}, 1),
	}
}

func (w *Worker) WakeActivation()  { select { case w.activateCh <- struct{}{}: default: } }
func (w *Worker) WakeProfileSync() { select { case w.profileCh <- struct{}{}: default: } }
func (w *Worker) WakeCleanup()     { select { case w.cleanupCh <- struct{}{}: default: } }

func retryBusy(ctx context.Context, fn func() error) error {
	for i := 0; i < 12; i++ {
		err := fn()
		if !errors.Is(err, poller.ErrBusy) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
	return poller.ErrBusy
}

func (w *Worker) RunActivationQueue(ctx context.Context) {
	if err := w.Store.AbandonRunningActivations(ctx); err != nil && ctx.Err() == nil {
		log.Printf("aktivasi: gagal menandai aktivasi terputus: %v", err)
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			act, err := w.Store.TakeActivation(ctx)
			if errors.Is(err, store.ErrNotFound) {
				break
			}
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("aktivasi: gagal membaca antrean: %v", err)
				}
				break
			}
			w.runActivation(ctx, act)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.activateCh:
		}
	}
}

func (w *Worker) runActivation(ctx context.Context, act store.Activation) {
	req := olt.ActivateRequest{
		PONPort: act.PONPort, Serial: act.Serial, ONUID: act.ONUID,
		LineProfile: act.LineProfile, ServiceProfile: act.ServiceProfile,
		Description: act.Description, PPPoEUsername: act.PPPoEUsername, Save: act.SaveConfig,
		PPPoEIPHost: act.PPPoEIPHost, SetPPPoEMode: act.SetPPPoEMode,
	}
	status, message := store.ActivationDone, ""
	var res poller.ActivateResult
	var err error
	switch {
	case act.OLTID == nil:
		err = errors.New("OLT sudah dihapus")
	case len(act.PPPoEPasswordEnc) > 0:
		req.PPPoEPassword, err = w.Box.Open(act.PPPoEPasswordEnc)
	}
	if err == nil {
		err = retryBusy(ctx, func() error {
			var e error
			res, e = w.Poller.ActivateONU(ctx, *act.OLTID, req)
			return e
		})
	}
	if ctx.Err() != nil {
		return
	}
	switch {
	case err != nil && res.ONUID > 0:
		status, message = store.ActivationPartial, err.Error()
	case err != nil:
		status, message = store.ActivationFailed, err.Error()
	case res.RefreshErr != nil:
		message = "ONU aktif; polling ulang gagal: " + res.RefreshErr.Error()
	}
	if ferr := w.Store.FinishActivation(context.WithoutCancel(ctx), act.ID, status, res.ONUID, message, res.Transcript); ferr != nil {
		log.Printf("aktivasi %d: gagal menyimpan hasil: %v", act.ID, ferr)
	}
}

func (w *Worker) RunProfileSyncQueue(ctx context.Context) {
	_ = w.Store.ClearProfileSyncing(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		ids, err := w.Store.TakeProfileSyncRequests(ctx)
		if err == nil {
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				now := time.Now()
				_ = w.Store.SetProfileSyncing(ctx, id, &now)
				err := retryBusy(ctx, func() error {
					return w.Poller.SyncProfiles(ctx, id)
				})
				if err != nil {
					_ = w.Store.RecordProfileSyncFailure(ctx, id, err.Error())
				}
				_ = w.Store.SetProfileSyncing(ctx, id, nil)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.profileCh:
		}
	}
}

func (w *Worker) RunCleanupQueue(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		job, err := w.Store.GetRunningCleanupJob(ctx)
		if err == nil {
			w.runCleanupJob(ctx, job)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.cleanupCh:
		}
	}
}

func (w *Worker) runCleanupJob(ctx context.Context, job store.CleanupJobRecord) {
	items, err := w.Store.ListPendingCleanupItems(ctx, job.ID)
	if err != nil {
		_ = w.Store.FinishCleanupJob(ctx, job.ID, "failed", err.Error())
		return
	}
	byOLT := map[int64][]store.CleanupJobItemRecord{}
	for _, it := range items {
		byOLT[it.OLTID] = append(byOLT[it.OLTID], it)
	}
	for oltID, group := range byOLT {
		if ctx.Err() != nil {
			return
		}
		reqs := make([]olt.ONURef, 0, len(group))
		for _, it := range group {
			reqs = append(reqs, olt.ONURef{PONPort: it.PONPort, ONUID: it.ONUID, Serial: it.Serial})
		}
		var delRes poller.DeleteResult
		err := retryBusy(ctx, func() error {
			var e error
			delRes, e = w.Poller.DeleteONUs(ctx, oltID, reqs)
			return e
		})
		now := time.Now()
		var logs []store.CleanupLogRecord
		for i, it := range group {
			if err != nil {
				group[i].Status = "failed"
				group[i].Message = err.Error()
			} else if i < len(delRes.Outcomes) {
				if delRes.Outcomes[i].Error != "" {
					group[i].Status = "failed"
					group[i].Message = delRes.Outcomes[i].Error
				} else {
					group[i].Status = "deleted"
					group[i].Message = "ONU dihapus dari OLT"
				}
			}
			group[i].ProcessedAt = &now
			oid := it.OLTID
			logs = append(logs, store.CleanupLogRecord{
				DeletedAt: now, DeletedBy: job.StartedBy, OLTID: &oid, OLTName: it.OLTName,
				PONPort: it.PONPort, ONUID: it.ONUID, Serial: it.Serial, Description: it.Description,
				DeviceType: it.DeviceType, Category: it.Category, Status: group[i].Status, Message: group[i].Message,
			})
		}
		_ = w.Store.UpdateCleanupJobItems(ctx, job.ID, group)
		_ = w.Store.RecordCleanupLogs(ctx, logs)
	}
	_ = w.Store.FinishCleanupJob(ctx, job.ID, "completed", "")
}
