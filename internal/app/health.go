package app

import (
	"context"
	"errors"
	"time"

	"heed/internal/domain"
	"heed/internal/ports"
)

const streakWindow = 100

type SourceHealth struct {
	Source      domain.Source
	Last        ports.SyncRun
	HasRun      bool
	LastSuccess time.Time
	FailStreak  int
}

type HealthSnapshot struct {
	StartedAt time.Time
	Sources   []SourceHealth
}

type Health struct {
	started time.Time
	runs    ports.SyncLog
	sources []domain.Source
}

func NewHealth(started time.Time, runs ports.SyncLog, sources ...domain.Source) *Health {
	return &Health{started: started, runs: runs, sources: sources}
}

func (h *Health) Source(ctx context.Context, src domain.Source) (SourceHealth, error) {
	recent, err := h.runs.RecentSyncRuns(ctx, src, streakWindow)
	if err != nil {
		return SourceHealth{}, err
	}
	sh := SourceHealth{Source: src, FailStreak: failStreak(recent)}
	if len(recent) == 0 {
		return sh, nil
	}
	sh.Last, sh.HasRun = recent[0], true
	ok, err := h.runs.LastSuccessfulSyncRun(ctx, src)
	switch {
	case err == nil:
		sh.LastSuccess = ok.At
	case !errors.Is(err, domain.ErrNotFound):
		return SourceHealth{}, err
	}
	return sh, nil
}

func (h *Health) Snapshot(ctx context.Context) (HealthSnapshot, error) {
	snap := HealthSnapshot{StartedAt: h.started}
	for _, src := range h.sources {
		sh, err := h.Source(ctx, src)
		if err != nil {
			return HealthSnapshot{}, err
		}
		snap.Sources = append(snap.Sources, sh)
	}
	return snap, nil
}

func failStreak(newestFirst []ports.SyncRun) int {
	n := 0
	for _, r := range newestFirst {
		if r.OK {
			break
		}
		n++
	}
	return n
}
