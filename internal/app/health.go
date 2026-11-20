package app

import (
	"sort"
	"sync"
	"time"

	"ubot/internal/domain"
)

// SyncStatus is the outcome of the most recent sync of one source.
type SyncStatus struct {
	Source domain.Source
	At     time.Time
	OK     bool
	Error  string
	Report SyncReport
}

// HealthSnapshot is a point-in-time view of the bot's state.
type HealthSnapshot struct {
	StartedAt time.Time
	Syncs     []SyncStatus
}

// Health collects operational state for the /status command.
type Health struct {
	mu      sync.RWMutex
	started time.Time
	syncs   map[domain.Source]SyncStatus
}

// NewHealth creates a Health started at t.
func NewHealth(started time.Time) *Health {
	return &Health{started: started, syncs: map[domain.Source]SyncStatus{}}
}

// RecordSync stores the result of a sync run.
func (h *Health) RecordSync(r SyncReport, err error) {
	st := SyncStatus{Source: r.Source, At: r.At, OK: err == nil, Report: r}
	if err != nil {
		msg := err.Error()
		if rs := []rune(msg); len(rs) > 300 {
			msg = string(rs[:299]) + "…"
		}
		st.Error = msg
	}
	h.mu.Lock()
	h.syncs[r.Source] = st
	h.mu.Unlock()
}

// Snapshot returns the current state.
func (h *Health) Snapshot() HealthSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	snap := HealthSnapshot{StartedAt: h.started}
	for _, s := range h.syncs {
		snap.Syncs = append(snap.Syncs, s)
	}
	sort.Slice(snap.Syncs, func(i, j int) bool { return snap.Syncs[i].Source < snap.Syncs[j].Source })
	return snap
}
