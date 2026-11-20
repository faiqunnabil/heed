package app

import (
	"context"
	"errors"
	"time"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
)

var (
	ErrNotActive          = errors.New("item is not open")
	ErrInvalidSnooze      = errors.New("snooze must be between 1 minute and 7 days")
	ErrTooCloseToDeadline = errors.New("deadline is too close to snooze")
)

const (
	MaxSnooze    = 7 * 24 * time.Hour
	snoozeMargin = 5 * time.Minute
)

type Tasks struct {
	repo  ports.ItemRepository
	clock clock.Clock
}

func NewTasks(repo ports.ItemRepository, clk clock.Clock) *Tasks {
	return &Tasks{repo: repo, clock: clk}
}

func (t *Tasks) Upcoming(ctx context.Context, within time.Duration, limit int) ([]domain.Item, error) {
	now := t.clock.Now()
	var until time.Time
	if within > 0 {
		until = now.Add(within)
	}
	return t.repo.ListUpcoming(ctx, now, until, limit)
}

func (t *Tasks) OpenCount(ctx context.Context) (int, error) {
	items, err := t.repo.ListActive(ctx)
	return len(items), err
}

func (t *Tasks) Get(ctx context.Context, id int64) (domain.Item, error) {
	return t.repo.Get(ctx, id)
}

func (t *Tasks) Complete(ctx context.Context, id int64) (domain.Item, error) {
	return t.finish(ctx, id, domain.StatusDone)
}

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
