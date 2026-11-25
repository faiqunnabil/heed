package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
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
	Changes  SyncChanges
}

type DeadlineChange struct {
	Item domain.Item
	From time.Time
}

type SyncChanges struct {
	New       []domain.Item
	Moved     []DeadlineChange
	Submitted []domain.Item
}

func (c SyncChanges) Empty() bool {
	return len(c.New) == 0 && len(c.Moved) == 0 && len(c.Submitted) == 0
}

type ChangeNotifier interface {
	NotifyChanges(ctx context.Context, src domain.Source, c SyncChanges) error
}

type Syncer struct {
	src   ports.Source
	repo  ports.ItemRepository
	runs  ports.SyncLog
	clock clock.Clock
	log   *slog.Logger

	mu         sync.Mutex
	alerter    ports.Alerter
	alertAfter int
	changes    ChangeNotifier
	submitted  ports.SubmissionChecker
	courses    ports.CourseDirectory
}

func NewSyncer(src ports.Source, repo ports.ItemRepository, runs ports.SyncLog, clk clock.Clock, log *slog.Logger) *Syncer {
	if log == nil {
		log = slog.Default()
	}
	return &Syncer{src: src, repo: repo, runs: runs, clock: clk, log: log}
}

func (s *Syncer) SetAlerter(a ports.Alerter, after int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerter, s.alertAfter = a, after
}

func (s *Syncer) SetCourseDirectory(d ports.CourseDirectory) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.courses = d
}

func (s *Syncer) SetSubmissionChecker(c ports.SubmissionChecker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.submitted = c
}

func (s *Syncer) SetChangeNotifier(n ChangeNotifier) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changes = n
}

func (s *Syncer) Run(ctx context.Context) (SyncReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	start := s.clock.Now()
	rep, err := s.sync(ctx, start)
	s.record(ctx, start, rep, err)
	if err == nil {
		s.log.Info("sync finished", "source", rep.Source, "fetched", rep.Fetched,
			"added", rep.Added, "updated", rep.Updated, "reopened", rep.Reopened,
			"removed", rep.Removed, "ignored", rep.Ignored)
		s.announce(ctx, rep)
	}
	return rep, err
}

func (s *Syncer) announce(ctx context.Context, rep SyncReport) {
	if s.changes == nil || rep.Changes.Empty() {
		return
	}
	if err := s.changes.NotifyChanges(ctx, rep.Source, rep.Changes); err != nil {
		s.log.Warn("change notification failed", "source", rep.Source, "error", err)
	}
}

func (s *Syncer) sync(ctx context.Context, now time.Time) (SyncReport, error) {
	rep := SyncReport{Source: s.src.Name(), At: now}
	fetched, err := s.src.Fetch(ctx)
	if err != nil {
		return rep, fmt.Errorf("fetch %s: %w", s.src.Name(), err)
	}
	s.nameCourses(ctx, fetched)
	existing, err := s.repo.ListBySource(ctx, s.src.Name())
	if err != nil {
		return rep, fmt.Errorf("list %s items: %w", s.src.Name(), err)
	}
	plan, rep := planSync(now, s.src.Name(), existing, fetched, s.checkSubmissions(ctx, now, existing, fetched))
	if !plan.Empty() {
		if err := s.repo.Apply(ctx, plan); err != nil {
			return rep, fmt.Errorf("apply %s changes: %w", s.src.Name(), err)
		}
	}
	return rep, nil
}

func (s *Syncer) record(ctx context.Context, start time.Time, rep SyncReport, runErr error) {
	// A source that was never connected is a setup step, not a sync failure.
	if errors.Is(runErr, ports.ErrSourceNotConfigured) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	src := s.src.Name()
	recent, streakErr := s.runs.RecentSyncRuns(ctx, src, streakWindow)
	prev := failStreak(recent)

	run := ports.SyncRun{
		Source: src, At: start, Duration: s.clock.Now().Sub(start), OK: runErr == nil,
		Fetched: rep.Fetched, Added: rep.Added, Updated: rep.Updated,
		Reopened: rep.Reopened, Removed: rep.Removed, Ignored: rep.Ignored,
	}
	if runErr != nil {
		run.Error = truncateRunes(runErr.Error(), 300)
	}
	if err := s.runs.RecordSyncRun(ctx, run); err != nil {
		s.log.Warn("recording sync run failed", "source", src, "error", err)
		return
	}
	if streakErr != nil {
		s.log.Warn("reading sync history failed", "source", src, "error", streakErr)
		return
	}
	s.alert(ctx, src, prev, runErr)
}

func (s *Syncer) alert(ctx context.Context, src domain.Source, prev int, runErr error) {
	if s.alerter == nil || s.alertAfter <= 0 {
		return
	}
	var err error
	switch {
	case runErr != nil && prev+1 == s.alertAfter:
		err = s.alerter.SyncFailing(ctx, src, prev+1, runErr)
	case runErr == nil && prev >= s.alertAfter:
		err = s.alerter.SyncRecovered(ctx, src, prev)
	}
	if err != nil {
		s.log.Warn("sync alert failed", "source", src, "error", err)
	}
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (s *Syncer) nameCourses(ctx context.Context, items []domain.Item) {
	if s.courses == nil {
		return
	}
	names, err := s.courses.CourseNames(ctx)
	switch {
	case errors.Is(err, ports.ErrSourceNotConfigured):
		return
	case err != nil:
		s.log.Warn("loading course names failed", "source", s.src.Name(), "error", err)
		return
	}
	for i := range items {
		if name, ok := names[items[i].Course]; ok {
			items[i].Course = name
		}
	}
}

func (s *Syncer) checkSubmissions(ctx context.Context, now time.Time, existing, fetched []domain.Item) map[string]bool {
	if s.submitted == nil {
		return nil
	}
	finished := map[string]bool{}
	for _, e := range existing {
		if e.Status == domain.StatusDone || e.Status == domain.StatusDismissed {
			finished[e.ExternalID] = true
		}
	}
	var candidates []string
	for _, f := range fetched {
		if f.ExternalID != "" && !finished[f.ExternalID] && !f.DueAt.Before(now.Add(-gracePast)) {
			candidates = append(candidates, f.ExternalID)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	submitted, err := s.submitted.Submitted(ctx, candidates)
	switch {
	case errors.Is(err, ports.ErrSourceNotConfigured):
		return nil
	case err != nil:
		s.log.Warn("submission check failed", "source", s.src.Name(), "error", err)
	}
	return submitted
}

func planSync(now time.Time, src domain.Source, existing, fetched []domain.Item, submitted map[string]bool) (ports.ChangeSet, SyncReport) {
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
			if submitted[ext] {
				f.Status = domain.StatusDone
			}
			cs.Insert = append(cs.Insert, f)
			rep.Added++
			if len(existing) > 0 && f.DueAt.After(now) && !submitted[ext] {
				rep.Changes.New = append(rep.Changes.New, f)
			}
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
			if e.Status == domain.StatusOpen && f.DueAt.After(now) && !submitted[ext] {
				u := e
				u.Title, u.Course, u.URL, u.DueAt = f.Title, f.Course, f.URL, f.DueAt
				rep.Changes.Moved = append(rep.Changes.Moved, DeadlineChange{Item: u, From: e.DueAt})
			}
		}
		switch {
		case submitted[ext] && (e.Status == domain.StatusOpen || e.Status == domain.StatusRemoved):
			cs.SetStatus = append(cs.SetStatus, ports.StatusChange{ID: e.ID, Status: domain.StatusDone})
			done := e
			done.Title, done.Course, done.URL, done.DueAt = f.Title, f.Course, f.URL, f.DueAt
			rep.Changes.Submitted = append(rep.Changes.Submitted, done)
		case e.Status == domain.StatusRemoved:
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
