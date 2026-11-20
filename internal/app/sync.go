package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
)

const gracePast = 24 * time.Hour

type SyncReport struct {
	Source   domain.Source
	At       time.Time
	Fetched  int
	Added    int
	Updated  int
	Reopened int
	Removed  int
	Ignored  int
}

type Syncer struct {
	src    ports.Source
	repo   ports.ItemRepository
	clock  clock.Clock
	health *Health
	log    *slog.Logger
}

func NewSyncer(src ports.Source, repo ports.ItemRepository, clk clock.Clock, health *Health, log *slog.Logger) *Syncer {
	if log == nil {
		log = slog.Default()
	}
	return &Syncer{src: src, repo: repo, clock: clk, health: health, log: log}
}

func (s *Syncer) Run(ctx context.Context) (SyncReport, error) {
	now := s.clock.Now()
	rep := SyncReport{Source: s.src.Name(), At: now}

	fail := func(err error) (SyncReport, error) {
		if s.health != nil {
			s.health.RecordSync(rep, err)
		}
		return rep, err
	}

	fetched, err := s.src.Fetch(ctx)
	if err != nil {
		return fail(fmt.Errorf("fetch %s: %w", s.src.Name(), err))
	}
	existing, err := s.repo.ListBySource(ctx, s.src.Name())
	if err != nil {
		return fail(fmt.Errorf("list %s items: %w", s.src.Name(), err))
	}

	plan, rep := planSync(now, s.src.Name(), existing, fetched)
	if !plan.Empty() {
		if err := s.repo.Apply(ctx, plan); err != nil {
			return fail(fmt.Errorf("apply %s changes: %w", s.src.Name(), err))
		}
	}
	if s.health != nil {
		s.health.RecordSync(rep, nil)
	}
	s.log.Info("sync finished", "source", rep.Source, "fetched", rep.Fetched,
		"added", rep.Added, "updated", rep.Updated, "reopened", rep.Reopened,
		"removed", rep.Removed, "ignored", rep.Ignored)
	return rep, nil
}

func planSync(now time.Time, src domain.Source, existing, fetched []domain.Item) (ports.ChangeSet, SyncReport) {
	rep := SyncReport{Source: src, At: now}
	cs := ports.ChangeSet{At: now}

	var order []string
	latest := make(map[string]domain.Item, len(fetched))
	for _, f := range fetched {
		if f.ExternalID == "" {
			rep.Ignored++
			continue
		}
		if _, seen := latest[f.ExternalID]; !seen {
			order = append(order, f.ExternalID)
		}
		latest[f.ExternalID] = f
	}
	rep.Fetched = len(order)

	known := make(map[string]domain.Item, len(existing))
	for _, e := range existing {
		known[e.ExternalID] = e
	}

	for _, ext := range order {
		f := latest[ext]
		e, ok := known[ext]
		if !ok {
			if f.DueAt.Before(now.Add(-gracePast)) {
				rep.Ignored++
				continue
			}
			f.Source, f.Status = src, domain.StatusOpen
			cs.Insert = append(cs.Insert, f)
			rep.Added++
			continue
		}

		dueChanged := !e.DueAt.Equal(f.DueAt)
		if dueChanged || !e.SameContent(f) {
			u := e
			u.Title, u.Course, u.URL, u.Description, u.DueAt = f.Title, f.Course, f.URL, f.Description, f.DueAt
			cs.Update = append(cs.Update, u)
			rep.Updated++
		}
		if dueChanged {
			cs.ResetReminders = append(cs.ResetReminders, e.ID)
		}
		if e.Status == domain.StatusRemoved {
			cs.SetStatus = append(cs.SetStatus, ports.StatusChange{ID: e.ID, Status: domain.StatusOpen})
			rep.Reopened++
		}
	}

	if len(order) > 0 {
		for _, e := range existing {
			if e.Status != domain.StatusOpen || !e.DueAt.After(now) {
				continue
			}
			if _, still := latest[e.ExternalID]; still {
				continue
			}
			cs.SetStatus = append(cs.SetStatus, ports.StatusChange{ID: e.ID, Status: domain.StatusRemoved})
			rep.Removed++
		}
	}
	return cs, rep
}
