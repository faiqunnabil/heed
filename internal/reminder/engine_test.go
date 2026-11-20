package reminder_test

import (
	"testing"
	"time"

	"ubot/internal/domain"
	"ubot/internal/reminder"
)

var wib = time.FixedZone("WIB", 7*3600)

func at(h, m int) time.Time { return time.Date(2026, 11, 20, h, m, 0, 0, wib) }

func policy() reminder.Policy {
	return reminder.Policy{
		Offsets:      []time.Duration{72 * time.Hour, 24 * time.Hour, 3 * time.Hour},
		UrgentWithin: 2 * time.Hour,
		Location:     wib,
	}
}

func item(id int64, due time.Time) domain.Item {
	return domain.Item{ID: id, Title: "Tugas", Status: domain.StatusOpen, DueAt: due}
}

func TestEvaluate(t *testing.T) {
	now := at(12, 0)

	tests := []struct {
		name       string
		item       domain.Item
		sent       reminder.Sent
		wantNone   bool
		wantReason reminder.Reason
		wantOffset time.Duration
		wantMarks  int
		wantClear  bool
	}{
		{
			name:     "far in the future",
			item:     item(1, now.Add(5*24*time.Hour)),
			wantNone: true,
		},
		{
			name:       "first offset reached",
			item:       item(1, now.Add(71*time.Hour)),
			wantReason: reminder.ReasonOffset,
			wantOffset: 72 * time.Hour,
			wantMarks:  1,
		},
		{
			name:     "offset already sent",
			item:     item(1, now.Add(70*time.Hour)),
			sent:     reminder.Sent{1: {72 * time.Hour: {}}},
			wantNone: true,
		},
		{
			name:       "discovered late: only the most urgent offset fires, all are marked",
			item:       item(1, now.Add(2*time.Hour)),
			wantReason: reminder.ReasonOffset,
			wantOffset: 3 * time.Hour,
			wantMarks:  3,
		},
		{
			name:       "partially sent: remaining triggered offsets are marked",
			item:       item(1, now.Add(2*time.Hour)),
			sent:       reminder.Sent{1: {72 * time.Hour: {}}},
			wantReason: reminder.ReasonOffset,
			wantOffset: 3 * time.Hour,
			wantMarks:  2,
		},
		{
			name:     "overdue",
			item:     item(1, now.Add(-time.Minute)),
			wantNone: true,
		},
		{
			name: "done",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.Status = domain.StatusDone
				return i
			}(),
			wantNone: true,
		},
		{
			name: "dismissed",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.Status = domain.StatusDismissed
				return i
			}(),
			wantNone: true,
		},
		{
			name: "removed",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.Status = domain.StatusRemoved
				return i
			}(),
			wantNone: true,
		},
		{
			name: "snoozed",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.SnoozedUntil = now.Add(30 * time.Minute)
				return i
			}(),
			wantNone: true,
		},
		{
			name: "snooze expired and nothing else due",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.SnoozedUntil = now.Add(-time.Minute)
				return i
			}(),
			sent:       reminder.Sent{1: {72 * time.Hour: {}, 24 * time.Hour: {}, 3 * time.Hour: {}}},
			wantReason: reminder.ReasonSnoozeEnded,
			wantClear:  true,
		},
		{
			name: "snooze expired and a new offset is due",
			item: func() domain.Item {
				i := item(1, now.Add(2*time.Hour))
				i.SnoozedUntil = now.Add(-time.Minute)
				return i
			}(),
			sent:       reminder.Sent{1: {72 * time.Hour: {}, 24 * time.Hour: {}}},
			wantReason: reminder.ReasonOffset,
			wantOffset: 3 * time.Hour,
			wantMarks:  1,
			wantClear:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := reminder.Evaluate(policy(), now, []domain.Item{tc.item}, tc.sent)
			if tc.wantNone {
				if len(got) != 0 {
					t.Fatalf("expected no decision, got %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("expected 1 decision, got %d: %+v", len(got), got)
			}
			d := got[0]
			if d.Reason != tc.wantReason {
				t.Errorf("reason = %v, want %v", d.Reason, tc.wantReason)
			}
			if d.Offset != tc.wantOffset {
				t.Errorf("offset = %v, want %v", d.Offset, tc.wantOffset)
			}
			if len(d.Triggered) != tc.wantMarks {
				t.Errorf("triggered = %v, want %d entries", d.Triggered, tc.wantMarks)
			}
			if d.ClearSnooze != tc.wantClear {
				t.Errorf("ClearSnooze = %v, want %v", d.ClearSnooze, tc.wantClear)
			}
		})
	}
}

func TestQuietHours(t *testing.T) {
	p := policy()
	p.Quiet = reminder.QuietHours{Enabled: true, Start: 23 * time.Hour, End: 6 * time.Hour}

	// 02:00 local: quiet. A deadline 20h away is deferred...
	now := at(2, 0)
	far := item(1, now.Add(20*time.Hour))
	if got := reminder.Evaluate(p, now, []domain.Item{far}, nil); len(got) != 0 {
		t.Fatalf("expected deferral during quiet hours, got %+v", got)
	}
	// ...but a deadline 90 minutes away is urgent and goes through.
	near := item(2, now.Add(90*time.Minute))
	if got := reminder.Evaluate(p, now, []domain.Item{near}, nil); len(got) != 1 {
		t.Fatalf("expected urgent reminder during quiet hours, got %+v", got)
	}
	// After quiet hours the deferred reminder is delivered (not lost).
	morning := at(7, 0)
	far2 := item(1, morning.Add(20*time.Hour))
	if got := reminder.Evaluate(p, morning, []domain.Item{far2}, nil); len(got) != 1 {
		t.Fatalf("expected reminder after quiet hours, got %+v", got)
	}
}

func TestQuietHoursContains(t *testing.T) {
	wrap := reminder.QuietHours{Enabled: true, Start: 23 * time.Hour, End: 6 * time.Hour}
	day := reminder.QuietHours{Enabled: true, Start: 13 * time.Hour, End: 15 * time.Hour}
	off := reminder.QuietHours{}
	equal := reminder.QuietHours{Enabled: true, Start: time.Hour, End: time.Hour}

	cases := []struct {
		name string
		q    reminder.QuietHours
		h, m int
		want bool
	}{
		{"wrap late evening", wrap, 23, 30, true},
		{"wrap early morning", wrap, 5, 59, true},
		{"wrap boundary end", wrap, 6, 0, false},
		{"wrap midday", wrap, 12, 0, false},
		{"same-day inside", day, 14, 0, true},
		{"same-day outside", day, 15, 0, false},
		{"disabled", off, 3, 0, false},
		{"start equals end", equal, 1, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.q.Contains(at(c.h, c.m), wib); got != c.want {
				t.Errorf("Contains(%02d:%02d) = %v, want %v", c.h, c.m, got, c.want)
			}
		})
	}
}

func TestEvaluateOrdering(t *testing.T) {
	now := at(12, 0)
	items := []domain.Item{
		item(3, now.Add(2*time.Hour)),
		item(1, now.Add(1*time.Hour)),
		item(2, now.Add(1*time.Hour)),
	}
	got := reminder.Evaluate(policy(), now, items, nil)
	if len(got) != 3 {
		t.Fatalf("expected 3 decisions, got %d", len(got))
	}
	wantIDs := []int64{1, 2, 3}
	for i, d := range got {
		if d.Item.ID != wantIDs[i] {
			t.Errorf("position %d: got ID %d, want %d", i, d.Item.ID, wantIDs[i])
		}
	}
}
