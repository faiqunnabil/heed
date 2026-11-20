package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/reminder"
	"heed/internal/store/memory"
)

var (
	wib    = time.FixedZone("WIB", 7*3600)
	t0     = time.Date(2026, 11, 20, 12, 0, 0, 0, wib)
	quiet  = slog.New(slog.NewTextHandler(io.Discard, nil))
	policy = reminder.Policy{
		Offsets:  []time.Duration{72 * time.Hour, 24 * time.Hour, 3 * time.Hour},
		Location: wib,
	}
)

type fakeSource struct {
	items []domain.Item
	err   error
}

func (f *fakeSource) Name() domain.Source { return domain.SourceBrone }
func (f *fakeSource) Fetch(context.Context) ([]domain.Item, error) {
	return append([]domain.Item(nil), f.items...), f.err
}

type fakeNotifier struct {
	calls    []reminder.Decision
	failNext int
}

func (n *fakeNotifier) Notify(_ context.Context, d reminder.Decision) error {
	n.calls = append(n.calls, d)
	if n.failNext > 0 {
		n.failNext--
		return errors.New("discord unavailable")
	}
	return nil
}

func feedItem(ext string, due time.Time) domain.Item {
	return domain.Item{Source: domain.SourceBrone, ExternalID: ext, Title: "Tugas " + ext, Course: "MK", DueAt: due}
}

type env struct {
	clk  *clock.Fake
	repo *memory.Store
	src  *fakeSource
	sync *app.Syncer
}

func newEnv(items ...domain.Item) *env {
	e := &env{clk: clock.NewFake(t0), repo: memory.New(), src: &fakeSource{items: items}}
	e.sync = app.NewSyncer(e.src, e.repo, e.clk, app.NewHealth(t0), quiet)
	return e
}

func (e *env) run(t *testing.T) app.SyncReport {
	t.Helper()
	rep, err := e.sync.Run(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	return rep
}

func (e *env) itemByExt(t *testing.T, ext string) domain.Item {
	t.Helper()
	items, _ := e.repo.ListBySource(context.Background(), domain.SourceBrone)
	for _, it := range items {
		if it.ExternalID == ext {
			return it
		}
	}
	t.Fatalf("item %q not found", ext)
	return domain.Item{}
}

// ---- Syncer ---------------------------------------------------------------

func TestSyncAddsAndIsIdempotent(t *testing.T) {
	e := newEnv(
		feedItem("a", t0.Add(48*time.Hour)),
		feedItem("old", t0.Add(-72*time.Hour)), // long overdue: ignored
		feedItem("b", t0.Add(5*time.Hour)),
	)
	rep := e.run(t)
	if rep.Added != 2 || rep.Ignored != 1 || rep.Fetched != 3 {
		t.Fatalf("first run: %+v", rep)
	}
	rep = e.run(t)
	if rep.Added+rep.Updated+rep.Removed+rep.Reopened != 0 {
		t.Fatalf("second run must be a no-op: %+v", rep)
	}
}

func TestSyncDeduplicatesFeed(t *testing.T) {
	first := feedItem("a", t0.Add(48*time.Hour))
	second := first
	second.Title = "Judul terbaru"
	e := newEnv(first, second)
	rep := e.run(t)
	if rep.Added != 1 || rep.Fetched != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if got := e.itemByExt(t, "a").Title; got != "Judul terbaru" {
		t.Errorf("last occurrence must win, got %q", got)
	}
}

func TestSyncUpdatesContentAndRearmsRemindersWhenDueChanges(t *testing.T) {
	ctx := context.Background()
	due := t0.Add(2 * time.Hour)
	e := newEnv(feedItem("a", due))
	e.run(t)

	// Reminders fire and the user snoozes.
	n := &fakeNotifier{}
	rem := app.NewReminders(e.repo, e.repo, n, policy, e.clk, quiet)
	if sent, err := rem.Tick(ctx); err != nil || sent != 1 {
		t.Fatalf("tick: sent=%d err=%v", sent, err)
	}
	id := e.itemByExt(t, "a").ID

	// Title only: reminders stay untouched.
	e.src.items[0].Title = "Judul baru"
	if rep := e.run(t); rep.Updated != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if sent, _ := e.repo.SentForActive(ctx); len(sent[id]) == 0 {
		t.Fatal("content change must not clear reminder history")
	}

	// Deadline moved: history cleared, so offsets can fire again.
	e.src.items[0].DueAt = due.Add(30 * time.Hour)
	if rep := e.run(t); rep.Updated != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if sent, _ := e.repo.SentForActive(ctx); len(sent[id]) != 0 {
		t.Fatalf("deadline change must clear reminder history, got %v", sent[id])
	}
	if sent, err := rem.Tick(ctx); err != nil || sent != 1 {
		t.Fatalf("expected a fresh reminder after the deadline moved: sent=%d err=%v", sent, err)
	}
}

func TestSyncRemovesAndReopens(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)), feedItem("b", t0.Add(60*time.Hour)))
	e.run(t)

	e.src.items = e.src.items[:1] // b disappears
	if rep := e.run(t); rep.Removed != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if got := e.itemByExt(t, "b").Status; got != domain.StatusRemoved {
		t.Fatalf("status = %s", got)
	}

	e.src.items = append(e.src.items, feedItem("b", t0.Add(60*time.Hour)))
	if rep := e.run(t); rep.Reopened != 1 || rep.Updated != 0 {
		t.Fatalf("report: %+v", rep)
	}
	if got := e.itemByExt(t, "b").Status; got != domain.StatusOpen {
		t.Fatalf("status = %s", got)
	}
}

func TestSyncNeverTrustsAnEmptyFeed(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	e.run(t)
	e.src.items = nil
	if rep := e.run(t); rep.Removed != 0 {
		t.Fatalf("empty feed must not remove anything: %+v", rep)
	}
	if got := e.itemByExt(t, "a").Status; got != domain.StatusOpen {
		t.Fatalf("status = %s", got)
	}
}

func TestSyncKeepsUserDecisionsAndPastItems(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("done", t0.Add(48*time.Hour)), feedItem("soon", t0.Add(time.Hour)))
	e.run(t)
	tasks := app.NewTasks(e.repo, e.clk)
	if _, err := tasks.Complete(ctx, e.itemByExt(t, "done").ID); err != nil {
		t.Fatal(err)
	}

	// Both vanish from the feed (a third item keeps the feed non-empty);
	// "soon" is then already past its deadline.
	e.src.items = []domain.Item{feedItem("other", t0.Add(90*time.Hour))}
	e.clk.Advance(2 * time.Hour)
	rep := e.run(t)
	if rep.Removed != 0 {
		t.Fatalf("done and overdue items must not be marked removed: %+v", rep)
	}
	if got := e.itemByExt(t, "done").Status; got != domain.StatusDone {
		t.Errorf("done item status = %s", got)
	}
}

func TestSyncFetchErrorIsReportedAndRecorded(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	e.run(t)
	health := app.NewHealth(t0)
	e.sync = app.NewSyncer(e.src, e.repo, e.clk, health, quiet)
	e.src.err = errors.New("boom")

	if _, err := e.sync.Run(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
	snap := health.Snapshot()
	if len(snap.Syncs) != 1 || snap.Syncs[0].OK || snap.Syncs[0].Error == "" {
		t.Fatalf("health: %+v", snap)
	}
	if got := e.itemByExt(t, "a").Status; got != domain.StatusOpen {
		t.Errorf("a failed fetch must not change data, status = %s", got)
	}
}

// ---- Reminders ------------------------------------------------------------

func newReminders(e *env) (*app.Reminders, *fakeNotifier) {
	n := &fakeNotifier{}
	return app.NewReminders(e.repo, e.repo, n, policy, e.clk, quiet), n
}

func TestRemindersFireOncePerOffset(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(80*time.Hour)))
	e.run(t)
	rem, n := newReminders(e)

	tick := func() int {
		sent, err := rem.Tick(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}

	if tick() != 0 {
		t.Fatal("80h before the deadline nothing is due")
	}
	e.clk.Advance(9 * time.Hour) // 71h left -> 72h offset
	if tick() != 1 || tick() != 0 {
		t.Fatal("72h offset must fire exactly once")
	}
	e.clk.Advance(48 * time.Hour) // 23h left -> 24h offset
	if tick() != 1 {
		t.Fatal("24h offset must fire")
	}
	e.clk.Advance(21 * time.Hour) // 2h left -> 3h offset
	if tick() != 1 || tick() != 0 {
		t.Fatal("3h offset must fire exactly once")
	}
	if len(n.calls) != 3 {
		t.Fatalf("notifier calls = %d, want 3", len(n.calls))
	}
}

func TestRemindersRetryAfterNotifierFailure(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(2*time.Hour)))
	e.run(t)
	rem, n := newReminders(e)
	n.failNext = 1

	if sent, err := rem.Tick(ctx); err == nil || sent != 0 {
		t.Fatalf("first tick must fail: sent=%d err=%v", sent, err)
	}
	if sent, err := rem.Tick(ctx); err != nil || sent != 1 {
		t.Fatalf("second tick must retry and succeed: sent=%d err=%v", sent, err)
	}
	if sent, _ := rem.Tick(ctx); sent != 0 {
		t.Fatal("no duplicate after a successful retry")
	}
	if len(n.calls) != 2 {
		t.Fatalf("notifier calls = %d, want 2", len(n.calls))
	}
}

// cancellingNotifier simulates a shutdown that arrives while a reminder is being sent.
type cancellingNotifier struct{ cancel context.CancelFunc }

func (n *cancellingNotifier) Notify(ctx context.Context, _ reminder.Decision) error {
	n.cancel()
	return ctx.Err()
}

func TestRemindersRollBackEvenWhenContextIsCancelledMidDelivery(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(2*time.Hour)))
	e.run(t)

	ctx, cancel := context.WithCancel(context.Background())
	rem := app.NewReminders(e.repo, e.repo, &cancellingNotifier{cancel: cancel}, policy, e.clk, quiet)
	if _, err := rem.Tick(ctx); err == nil {
		t.Fatal("expected the delivery to fail")
	}

	// After restart the reminder must still be pending.
	rem2, n := newReminders(e)
	if sent, err := rem2.Tick(context.Background()); err != nil || sent != 1 {
		t.Fatalf("reminder was lost: sent=%d err=%v", sent, err)
	}
	if len(n.calls) != 1 {
		t.Fatalf("notifier calls = %d, want 1", len(n.calls))
	}
}

func TestRemindersSnoozeFlow(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(2*time.Hour)))
	e.run(t)
	rem, n := newReminders(e)
	tasks := app.NewTasks(e.repo, e.clk)
	id := e.itemByExt(t, "a").ID

	if sent, _ := rem.Tick(ctx); sent != 1 {
		t.Fatal("initial reminder expected")
	}
	if _, err := tasks.Snooze(ctx, id, 30*time.Minute); err != nil {
		t.Fatal(err)
	}
	if sent, _ := rem.Tick(ctx); sent != 0 {
		t.Fatal("snoozed item must stay silent")
	}

	e.clk.Advance(31 * time.Minute)
	if sent, err := rem.Tick(ctx); err != nil || sent != 1 {
		t.Fatalf("snooze end must notify: sent=%d err=%v", sent, err)
	}
	if last := n.calls[len(n.calls)-1]; last.Reason != reminder.ReasonSnoozeEnded {
		t.Fatalf("reason = %v", last.Reason)
	}
	if got := e.itemByExt(t, "a"); !got.SnoozedUntil.IsZero() {
		t.Fatal("snooze must be cleared after the notification")
	}
	if sent, _ := rem.Tick(ctx); sent != 0 {
		t.Fatal("no repeat after the snooze notification")
	}
}

func TestRemindersStopAfterComplete(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(80*time.Hour)))
	e.run(t)
	rem, _ := newReminders(e)
	tasks := app.NewTasks(e.repo, e.clk)
	if _, err := tasks.Complete(ctx, e.itemByExt(t, "a").ID); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(79 * time.Hour)
	if sent, _ := rem.Tick(ctx); sent != 0 {
		t.Fatal("completed items must not trigger reminders")
	}
}

// ---- Tasks ----------------------------------------------------------------

func TestTasksSnoozeRules(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(40*time.Minute)))
	e.run(t)
	tasks := app.NewTasks(e.repo, e.clk)
	id := e.itemByExt(t, "a").ID

	for _, bad := range []time.Duration{0, 30 * time.Second, 8 * 24 * time.Hour} {
		if _, err := tasks.Snooze(ctx, id, bad); !errors.Is(err, app.ErrInvalidSnooze) {
			t.Errorf("Snooze(%v) err = %v", bad, err)
		}
	}

	// 3h snooze on a deadline 40m away is clamped to deadline - 5m.
	it, err := tasks.Snooze(ctx, id, 3*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if want := t0.Add(35 * time.Minute); !it.SnoozedUntil.Equal(want) {
		t.Errorf("SnoozedUntil = %v, want %v", it.SnoozedUntil, want)
	}

	// Too close to the deadline: refuse.
	e.clk.Advance(37 * time.Minute)
	if _, err := tasks.Snooze(ctx, id, time.Hour); !errors.Is(err, app.ErrTooCloseToDeadline) {
		t.Errorf("err = %v, want ErrTooCloseToDeadline", err)
	}

	// Unknown and inactive items.
	if _, err := tasks.Snooze(ctx, 999, time.Hour); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if _, err := tasks.Complete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := tasks.Snooze(ctx, id, time.Hour); !errors.Is(err, app.ErrNotActive) {
		t.Errorf("err = %v, want ErrNotActive", err)
	}
}

func TestTasksCompleteDismissIdempotentAndUpcoming(t *testing.T) {
	ctx := context.Background()
	e := newEnv(
		feedItem("a", t0.Add(2*24*time.Hour)),
		feedItem("b", t0.Add(10*24*time.Hour)),
		feedItem("c", t0.Add(24*time.Hour)),
	)
	e.run(t)
	tasks := app.NewTasks(e.repo, e.clk)

	week, err := tasks.Upcoming(ctx, 7*24*time.Hour, 10)
	if err != nil || len(week) != 2 || week[0].ExternalID != "c" || week[1].ExternalID != "a" {
		t.Fatalf("week = %+v err=%v", week, err)
	}
	all, _ := tasks.Upcoming(ctx, 0, 10)
	if len(all) != 3 {
		t.Fatalf("all = %d, want 3", len(all))
	}
	if limited, _ := tasks.Upcoming(ctx, 0, 1); len(limited) != 1 {
		t.Fatal("limit not honoured")
	}

	id := e.itemByExt(t, "a").ID
	for i := 0; i < 2; i++ {
		it, err := tasks.Complete(ctx, id)
		if err != nil || it.Status != domain.StatusDone {
			t.Fatalf("Complete #%d: %+v %v", i, it, err)
		}
	}
	if it, err := tasks.Dismiss(ctx, e.itemByExt(t, "b").ID); err != nil || it.Status != domain.StatusDismissed {
		t.Fatalf("Dismiss: %+v %v", it, err)
	}
	if n, _ := tasks.OpenCount(ctx); n != 1 {
		t.Fatalf("OpenCount = %d, want 1", n)
	}
}

// Compile time proof that the memory store satisfies every port it is used for.
var (
	_ ports.ItemRepository = (*memory.Store)(nil)
	_ ports.ReminderLog    = (*memory.Store)(nil)
	_ ports.Source         = (*fakeSource)(nil)
	_ ports.Notifier       = (*fakeNotifier)(nil)
)
