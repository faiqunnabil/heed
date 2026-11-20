package reminder

import (
	"sort"
	"time"

	"heed/internal/domain"
)

type Reason int

const (
	ReasonOffset Reason = iota + 1
	ReasonSnoozeEnded
)

type QuietHours struct {
	Enabled bool
	Start   time.Duration
	End     time.Duration
}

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

type Policy struct {
	Offsets      []time.Duration
	Quiet        QuietHours
	UrgentWithin time.Duration
	Location     *time.Location
}

type Decision struct {
	At          time.Time
	Item        domain.Item
	Reason      Reason
	Offset      time.Duration
	Triggered   []time.Duration
	ClearSnooze bool
}

func (d Decision) Remaining() time.Duration { return d.Item.DueAt.Sub(d.At) }

type Sent map[int64]map[time.Duration]struct{}

func (s Sent) Has(id int64, off time.Duration) bool {
	_, ok := s[id][off]
	return ok
}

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
