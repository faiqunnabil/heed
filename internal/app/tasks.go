package app

import (
	"context"
	"errors"
	"time"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
)

// Errors returned by Tasks.
var (
	ErrNotActive          = errors.New("item is not open")
	ErrInvalidSnooze      = errors.New("snooze must be between 1 minute and 7 days")
	ErrTooCloseToDeadline = errors.New("deadline is too close to snooze")
)

const (
	// MaxSnooze is the longest allowed snooze.
	MaxSnooze = 7 * 24 * time.Hour
	// snoozeMargin keeps the end of a snooze clear of the deadline itself.
	snoozeMargin = 5 * time.Minute
)

// Tasks groups the use cases a user can trigger on items. Chat adapters call
// these methods; they contain no presentation logic.
type Tasks struct {
	repo  ports.ItemRepository
	clock clock.Clock
}

// NewTasks creates Tasks.
func NewTasks(repo ports.ItemRepository, clk clock.Clock) *Tasks {
	return &Tasks{repo: repo, clock: clk}
}

// Upcoming lists open items due within the given window starting now.
// A non-positive window means "no upper bound".
func (t *Tasks) Upcoming(ctx context.Context, within time.Duration, limit int) ([]domain.Item, error) {
	now := t.clock.Now()
	var until time.Time
	if within > 0 {
		until = now.Add(within)
	}
	return t.repo.ListUpcoming(ctx, now, until, limit)
}

// OpenCount returns the number of open items.
func (t *Tasks) OpenCount(ctx context.Context) (int, error) {
	items, err := t.repo.ListActive(ctx)
	return len(items), err
}

// Get returns one item.
func (t *Tasks) Get(ctx context.Context, id int64) (domain.Item, error) {
	return t.repo.Get(ctx, id)
}

// Complete marks an item as done. It is idempotent.
func (t *Tasks) Complete(ctx context.Context, id int64) (domain.Item, error) {
	return t.finish(ctx, id, domain.StatusDone)
}

// Dismiss mutes an item permanently. It is idempotent.
func (t *Tasks) Dismiss(ctx context.Context, id int64) (domain.Item, error) {
	return t.finish(ctx, id, domain.StatusDismissed)
}

func (t *Tasks) finish(ctx context.Context, id int64, st domain.Status) (domain.Item, error) {
	it, err := t.repo.Get(ctx, id)
	if err != nil {
		return domain.Item{}, err
	}
	if it.Status == st {
		return it, nil
	}
	if err := t.repo.SetStatus(ctx, id, st, t.clock.Now()); err != nil {
		return domain.Item{}, err
	}
	return t.repo.Get(ctx, id)
}

// Snooze suppresses reminders for d, but never past the deadline: the snooze
// is shortened so that it ends snoozeMargin before it.
func (t *Tasks) Snooze(ctx context.Context, id int64, d time.Duration) (domain.Item, error) {
	if d < time.Minute || d > MaxSnooze {
		return domain.Item{}, ErrInvalidSnooze
	}
	it, err := t.repo.Get(ctx, id)
	if err != nil {
		return domain.Item{}, err
	}
	if !it.Active() {
		return it, ErrNotActive
	}
	now := t.clock.Now()
	until := now.Add(d)
	if latest := it.DueAt.Add(-snoozeMargin); until.After(latest) {
		until = latest
	}
	if !until.After(now) {
		return it, ErrTooCloseToDeadline
	}
	if err := t.repo.SetSnooze(ctx, id, until, now); err != nil {
		return domain.Item{}, err
	}
	return t.repo.Get(ctx, id)
}
