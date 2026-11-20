package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/ports"
)

type fakeBriefSender struct {
	sent []app.BriefContent
	err  error
}

func (f *fakeBriefSender) SendBrief(_ context.Context, c app.BriefContent) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, c)
	return nil
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 11, day, hour, minute, 0, 0, wib)
}

func newBrief(e *env) (*app.Brief, *fakeBriefSender, *app.SettingsService) {
	svc := newSettings(e.repo)
	b := app.NewBrief(e.repo, e.repo, svc, e.clk, quiet)
	s := &fakeBriefSender{}
	b.SetSender(s)
	return b, s, svc
}

func TestBriefComposeBuckets(t *testing.T) {
	e := newEnv(
		feedItem("today", at(21, 23, 59)),
		feedItem("tomorrow", at(22, 12, 0)),
		feedItem("in3days", at(24, 23, 59)),
		feedItem("in4days", at(25, 0, 0)),
	)
	e.clk.Set(at(21, 6, 0))
	e.run(t)
	e.clk.Set(at(21, 6, 30))
	b, _, _ := newBrief(e)

	_ = e.repo.Apply(context.Background(), changeInsertOverdue(at(20, 23, 59)))

	c, err := b.Compose(context.Background(), e.clk.Now(), wib)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Today) != 1 || c.Today[0].ExternalID != "today" {
		t.Errorf("today = %+v", c.Today)
	}
	if len(c.Upcoming) != 2 || c.Upcoming[0].ExternalID != "tomorrow" || c.Upcoming[1].ExternalID != "in3days" {
		t.Errorf("upcoming = %+v", c.Upcoming)
	}
	if c.Overdue != 1 || !c.Day.Equal(at(21, 0, 0)) {
		t.Errorf("overdue = %d, day = %v", c.Overdue, c.Day)
	}
}

func TestBriefSentOncePerDayInWindow(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", at(21, 23, 59)))
	e.clk.Set(at(21, 5, 0))
	e.run(t)
	b, s, _ := newBrief(e)

	tick := func(when time.Time) bool {
		t.Helper()
		e.clk.Set(when)
		sent, err := b.Tick(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}

	if tick(at(21, 6, 29)) {
		t.Fatal("sent before the brief time")
	}
	if !tick(at(21, 6, 30)) {
		t.Fatal("not sent at the brief time")
	}
	if tick(at(21, 6, 31)) || tick(at(21, 8, 0)) {
		t.Fatal("sent twice on the same day")
	}
	if len(s.sent) != 1 || len(s.sent[0].Today) != 1 {
		t.Fatalf("sent = %+v", s.sent)
	}
	if tick(at(22, 10, 0)) {
		t.Fatal("sent more than three hours late")
	}
}

func TestBriefSkipsEmptyUnlessAlways(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.clk.Set(at(21, 6, 30))
	b, s, svc := newBrief(e)

	if sent, err := b.Tick(ctx); err != nil || sent || len(s.sent) != 0 {
		t.Fatalf("empty brief: sent=%v err=%v", sent, err)
	}

	if err := svc.Set(ctx, app.KeyBriefAlways, "on"); err != nil {
		t.Fatal(err)
	}
	e.clk.Set(at(22, 6, 30))
	if sent, err := b.Tick(ctx); err != nil || !sent || !s.sent[0].Empty() {
		t.Fatalf("always-send brief: sent=%v err=%v", sent, err)
	}
}

func TestBriefWaitsForQuietHoursToEnd(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", at(21, 23, 59)))
	e.clk.Set(at(21, 4, 0))
	e.run(t)
	b, _, svc := newBrief(e)
	if err := svc.Set(ctx, app.KeyBriefTime, "05:00"); err != nil {
		t.Fatal(err)
	}

	e.clk.Set(at(21, 5, 30))
	if sent, _ := b.Tick(ctx); sent {
		t.Fatal("sent during quiet hours")
	}
	e.clk.Set(at(21, 6, 0))
	if sent, _ := b.Tick(ctx); !sent {
		t.Fatal("not sent when quiet hours ended")
	}
}

func TestBriefDisabled(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", at(21, 23, 59)))
	e.clk.Set(at(21, 6, 30))
	b, _, svc := newBrief(e)
	if err := svc.Set(ctx, app.KeyBriefTime, "off"); err != nil {
		t.Fatal(err)
	}
	if sent, err := b.Tick(ctx); err != nil || sent {
		t.Fatalf("disabled brief: sent=%v err=%v", sent, err)
	}
}

func TestBriefRetriesAfterSendFailure(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", at(21, 23, 59)))
	e.clk.Set(at(21, 6, 0))
	e.run(t)
	b, s, _ := newBrief(e)

	s.err = errors.New("discord down")
	e.clk.Set(at(21, 6, 30))
	if _, err := b.Tick(ctx); err == nil {
		t.Fatal("expected the send error")
	}
	s.err = nil
	e.clk.Set(at(21, 6, 31))
	if sent, err := b.Tick(ctx); err != nil || !sent {
		t.Fatalf("retry after failure: sent=%v err=%v", sent, err)
	}
}

func changeInsertOverdue(due time.Time) (cs ports.ChangeSet) {
	cs.At = due
	cs.Insert = []domain.Item{{Source: domain.SourceBrone, ExternalID: "overdue", Title: "Lewat", Status: domain.StatusOpen, DueAt: due}}
	return cs
}
