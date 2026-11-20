// Package reminder decides which reminders are due. It is a pure function of
// its inputs: no I/O, no clock access, no global state. That makes the rules
// easy to test exhaustively.
//
// Rules, in short:
//
//   - Only open, not overdue, not snoozed items are considered.
//   - Each configured offset (e.g. 3d, 1d, 3h) fires at most once per item.
//   - If several offsets became due since the last evaluation (the bot was
//     offline, or the item was discovered late) only ONE reminder is produced,
//     for the most urgent offset, and all of them are marked as handled.
//   - During quiet hours reminders are deferred, unless the deadline is
//     closer than Policy.UrgentWithin. Deferred reminders are not lost.
//   - When a snooze expires and nothing else is due, a "snooze ended"
//     reminder is produced.
package reminder

import (
	"sort"
	"time"

	"heed/internal/domain"
)

// Reason explains why a reminder was produced.
type Reason int

const (
	// ReasonOffset means a configured offset before the deadline was reached.
	ReasonOffset Reason = iota + 1
	// ReasonSnoozeEnded means a snooze expired.
	ReasonSnoozeEnded
)

// QuietHours is a daily window in which reminders are deferred.
// Start and End are offsets from local midnight. A window that crosses
// midnight (Start > End, e.g. 23:00-06:00) is supported.
type QuietHours struct {
	Enabled bool
	Start   time.Duration
	End     time.Duration
}

// Contains reports whether t falls inside the quiet window when expressed in loc.
func (q QuietHours) Contains(t time.Time, loc *time.Location) bool {
	if !q.Enabled || q.Start == q.End {
		return false
	}
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	m := time.Duration(l.Hour())*time.Hour +
		time.Duration(l.Minute())*time.Minute +
		time.Duration(l.Second())*time.Second
	if q.Start < q.End {
		return m >= q.Start && m < q.End
	}
	return m >= q.Start || m < q.End
}

// Policy configures Evaluate.
type Policy struct {
	// Offsets are how long before the deadline a reminder should fire.
	Offsets []time.Duration
	// Quiet defines the do-not-disturb window.
	Quiet QuietHours
	// UrgentWithin disables quiet hours when the deadline is closer than this.
	UrgentWithin time.Duration
	// Location is used to interpret Quiet.
	Location *time.Location
}

// Decision is a reminder that should be delivered now.
type Decision struct {
	At     time.Time
	Item   domain.Item
	Reason Reason
	// Offset is the most urgent offset that triggered (ReasonOffset only).
	Offset time.Duration
	// Triggered lists every offset that became due and must be recorded as
	// handled once the reminder is delivered (ReasonOffset only).
	Triggered []time.Duration
	// ClearSnooze is true when the item carries an expired snooze that must
	// be cleared together with delivering this reminder.
	ClearSnooze bool
}

// Remaining returns the time left until the deadline at the moment of the decision.
func (d Decision) Remaining() time.Duration { return d.Item.DueAt.Sub(d.At) }

// Sent records which offsets were already handled per item ID.
type Sent map[int64]map[time.Duration]struct{}

// Has reports whether offset off was already handled for item id.
func (s Sent) Has(id int64, off time.Duration) bool {
	_, ok := s[id][off]
	return ok
}

// Evaluate returns the reminders that are due at now. The result is ordered
// by deadline (earliest first), then by item ID.
func Evaluate(p Policy, now time.Time, items []domain.Item, sent Sent) []Decision {
	quiet := p.Quiet.Contains(now, p.Location)

	var out []Decision
	for _, it := range items {
		if !it.Active() {
			continue
		}
		remaining := it.DueAt.Sub(now)
		if remaining <= 0 || it.Snoozed(now) {
			continue
		}
		if quiet && remaining > p.UrgentWithin {
			continue
		}

		var triggered []time.Duration
		for _, off := range p.Offsets {
			if remaining <= off && !sent.Has(it.ID, off) {
				triggered = append(triggered, off)
			}
		}
		hadSnooze := !it.SnoozedUntil.IsZero()

		switch {
		case len(triggered) > 0:
			sort.Slice(triggered, func(a, b int) bool { return triggered[a] > triggered[b] })
			out = append(out, Decision{
				At:          now,
				Item:        it,
				Reason:      ReasonOffset,
				Offset:      triggered[len(triggered)-1],
				Triggered:   triggered,
				ClearSnooze: hadSnooze,
			})
		case hadSnooze:
			out = append(out, Decision{
				At:          now,
				Item:        it,
				Reason:      ReasonSnoozeEnded,
				ClearSnooze: true,
			})
		}
	}

	sort.SliceStable(out, func(a, b int) bool {
		da, db := out[a].Item.DueAt, out[b].Item.DueAt
		if !da.Equal(db) {
			return da.Before(db)
		}
		return out[a].Item.ID < out[b].Item.ID
	})
	return out
}
