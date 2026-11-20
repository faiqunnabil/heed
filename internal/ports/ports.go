// Package ports declares the interfaces through which the application core
// talks to the outside world (databases, remote sites, chat platforms).
//
// Adapters implement these interfaces; the core only depends on this package.
package ports

import (
	"context"
	"time"

	"heed/internal/domain"
	"heed/internal/reminder"
)

// Source fetches the current set of items from an external system.
//
// Fetch must return the complete current snapshot, not a delta: items that
// are missing from the result are treated as removed at the source.
type Source interface {
	Name() domain.Source
	Fetch(ctx context.Context) ([]domain.Item, error)
}

// StatusChange sets the status of one item.
type StatusChange struct {
	ID     int64
	Status domain.Status
}

// ChangeSet is an atomic batch of modifications produced by a sync run.
type ChangeSet struct {
	// At is the timestamp recorded as the update time.
	At time.Time
	// Insert adds new items.
	Insert []domain.Item
	// Update rewrites the descriptive fields and the deadline of existing items (matched by ID).
	Update []domain.Item
	// SetStatus changes lifecycle states.
	SetStatus []StatusChange
	// ResetReminders forgets which reminders were sent and clears snoozes.
	ResetReminders []int64
}

// Empty reports whether the change set contains no modifications.
func (c ChangeSet) Empty() bool {
	return len(c.Insert) == 0 && len(c.Update) == 0 &&
		len(c.SetStatus) == 0 && len(c.ResetReminders) == 0
}

// ItemRepository persists items.
type ItemRepository interface {
	// ListBySource returns every item of the source (any status), ordered by ID.
	ListBySource(ctx context.Context, src domain.Source) ([]domain.Item, error)
	// ListActive returns every open item, ordered by deadline.
	ListActive(ctx context.Context) ([]domain.Item, error)
	// ListUpcoming returns open items due in [from, until). A zero until means unbounded.
	ListUpcoming(ctx context.Context, from, until time.Time, limit int) ([]domain.Item, error)
	// Get returns one item or domain.ErrNotFound.
	Get(ctx context.Context, id int64) (domain.Item, error)
	// Apply executes a ChangeSet atomically.
	Apply(ctx context.Context, cs ChangeSet) error
	// SetStatus changes the status of one item or returns domain.ErrNotFound.
	SetStatus(ctx context.Context, id int64, st domain.Status, at time.Time) error
	// SetSnooze suppresses reminders until the given time. A zero time clears the snooze.
	SetSnooze(ctx context.Context, id int64, until, at time.Time) error
}

// ReminderLog remembers which reminder offsets were already delivered.
type ReminderLog interface {
	// SentForActive returns the delivered offsets of every open item.
	SentForActive(ctx context.Context) (reminder.Sent, error)
	// MarkSent records offsets as delivered. It is idempotent.
	MarkSent(ctx context.Context, itemID int64, offsets []time.Duration, at time.Time) error
	// Unmark forgets offsets (used to roll back a failed delivery).
	Unmark(ctx context.Context, itemID int64, offsets []time.Duration) error
}

// Notifier delivers a reminder to the user.
type Notifier interface {
	Notify(ctx context.Context, d reminder.Decision) error
}
