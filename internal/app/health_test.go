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

type alert struct {
	failing  bool
	failures int
}

type fakeAlerter struct {
	alerts []alert
	err    error
}

func (a *fakeAlerter) SyncFailing(_ context.Context, _ domain.Source, failures int, _ error) error {
	a.alerts = append(a.alerts, alert{failing: true, failures: failures})
	return a.err
}

func (a *fakeAlerter) SyncRecovered(_ context.Context, _ domain.Source, failures int) error {
	a.alerts = append(a.alerts, alert{failures: failures})
	return a.err
}

func (e *env) runOutcome(fail bool) {
	if fail {
		e.src.err = errors.New("boom")
	} else {
		e.src.err = nil
	}
	_, _ = e.sync.Run(context.Background())
	e.clk.Advance(20 * time.Minute)
}

func TestSyncFailureAlertsOnceAndRecovers(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	al := &fakeAlerter{}
	e.sync.SetAlerter(al, 3)

	for _, fail := range []bool{false, true, true} {
		e.runOutcome(fail)
	}
	if len(al.alerts) != 0 {
		t.Fatalf("alerted before the threshold: %+v", al.alerts)
	}

	e.runOutcome(true)
	if len(al.alerts) != 1 || !al.alerts[0].failing || al.alerts[0].failures != 3 {
		t.Fatalf("third failure must alert once: %+v", al.alerts)
	}

	e.runOutcome(true)
	e.runOutcome(true)
	if len(al.alerts) != 1 {
		t.Fatalf("further failures must not alert again: %+v", al.alerts)
	}

	e.runOutcome(false)
	if len(al.alerts) != 2 || al.alerts[1].failing || al.alerts[1].failures != 5 {
		t.Fatalf("recovery must be announced with the streak length: %+v", al.alerts)
	}

	e.runOutcome(false)
	if len(al.alerts) != 2 {
		t.Fatalf("a second success must stay silent: %+v", al.alerts)
	}
}

func TestSyncRecoveryBelowThresholdIsSilent(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	al := &fakeAlerter{}
	e.sync.SetAlerter(al, 3)

	for _, fail := range []bool{true, true, false} {
		e.runOutcome(fail)
	}
	if len(al.alerts) != 0 {
		t.Fatalf("no alert expected: %+v", al.alerts)
	}
}

func TestSyncAlertFailureDoesNotFailSync(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	e.sync.SetAlerter(&fakeAlerter{err: errors.New("discord down")}, 1)
	e.src.err = errors.New("boom")
	if _, err := e.sync.Run(context.Background()); err == nil || err.Error() != "fetch brone: boom" {
		t.Fatalf("sync error = %v, want the fetch error", err)
	}
}

func TestSyncRunsAreRecorded(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)), feedItem("b", t0.Add(72*time.Hour)))
	e.runOutcome(false)
	e.runOutcome(true)

	runs, err := e.repo.RecentSyncRuns(ctx, domain.SourceBrone, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want 2", len(runs))
	}
	failed, ok := runs[0], runs[1]
	if failed.OK || failed.Error != "fetch brone: boom" || !failed.At.Equal(t0.Add(20*time.Minute)) {
		t.Errorf("failed run = %+v", failed)
	}
	if !ok.OK || ok.Error != "" || ok.Fetched != 2 || ok.Added != 2 || !ok.At.Equal(t0) {
		t.Errorf("successful run = %+v", ok)
	}
}

func TestHealthSnapshot(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	health := app.NewHealth(t0, e.repo, domain.SourceBrone)

	snap, err := health.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sources) != 1 || snap.Sources[0].HasRun || !snap.StartedAt.Equal(t0) {
		t.Fatalf("empty snapshot = %+v", snap)
	}

	e.runOutcome(false)
	e.runOutcome(true)
	e.runOutcome(true)

	sh, err := health.Source(ctx, domain.SourceBrone)
	if err != nil {
		t.Fatal(err)
	}
	if !sh.HasRun || sh.Last.OK || sh.FailStreak != 2 || !sh.LastSuccess.Equal(t0) {
		t.Fatalf("source health = %+v", sh)
	}
}

type fakeChangeNotifier struct{ calls []app.SyncChanges }

func (f *fakeChangeNotifier) NotifyChanges(_ context.Context, _ domain.Source, c app.SyncChanges) error {
	f.calls = append(f.calls, c)
	return nil
}

func TestSyncAnnouncesNewTasksAndDeadlineChanges(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)), feedItem("b", t0.Add(72*time.Hour)))
	cn := &fakeChangeNotifier{}
	e.sync.SetChangeNotifier(cn)

	e.run(t)
	if len(cn.calls) != 0 {
		t.Fatalf("the initial import must not be announced: %+v", cn.calls)
	}

	e.src.items = []domain.Item{
		feedItem("a", t0.Add(24*time.Hour)),
		feedItem("b", t0.Add(72*time.Hour)),
		feedItem("c", t0.Add(96*time.Hour)),
		feedItem("old", t0.Add(-2*time.Hour)),
	}
	e.run(t)
	if len(cn.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(cn.calls))
	}
	c := cn.calls[0]
	if len(c.New) != 1 || c.New[0].ExternalID != "c" {
		t.Errorf("new = %+v", c.New)
	}
	if len(c.Moved) != 1 || c.Moved[0].Item.ExternalID != "a" ||
		!c.Moved[0].From.Equal(t0.Add(48*time.Hour)) || !c.Moved[0].Item.DueAt.Equal(t0.Add(24*time.Hour)) {
		t.Errorf("moved = %+v", c.Moved)
	}

	e.run(t)
	if len(cn.calls) != 1 {
		t.Fatalf("an unchanged feed must stay silent: %+v", cn.calls)
	}
}

func TestSyncDoesNotAnnounceChangesToFinishedTasks(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	cn := &fakeChangeNotifier{}
	e.sync.SetChangeNotifier(cn)
	e.run(t)

	a := e.itemByExt(t, "a")
	if err := e.repo.SetStatus(ctx, a.ID, domain.StatusDone, t0); err != nil {
		t.Fatal(err)
	}
	e.src.items = []domain.Item{feedItem("a", t0.Add(24*time.Hour))}
	e.run(t)
	if len(cn.calls) != 0 {
		t.Fatalf("done task must not be announced: %+v", cn.calls)
	}
}

func TestSyncIgnoresUnconfiguredSource(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	al := &fakeAlerter{}
	e.sync.SetAlerter(al, 3)

	e.src.err = &ports.SourceError{Kind: ports.ErrSourceNotConfigured, Msg: "brone: not connected"}
	for range 5 {
		_, _ = e.sync.Run(ctx)
		e.clk.Advance(20 * time.Minute)
	}
	if runs, _ := e.repo.RecentSyncRuns(ctx, domain.SourceBrone, 10); len(runs) != 0 {
		t.Fatalf("unconfigured runs must not be recorded: %+v", runs)
	}

	e.runOutcome(false)
	if len(al.alerts) != 0 {
		t.Fatalf("connecting the source must not announce a recovery: %+v", al.alerts)
	}
}

type fakeChecker struct {
	submitted map[string]bool
	err       error
	asked     [][]string
}

func (f *fakeChecker) Submitted(_ context.Context, ids []string) (map[string]bool, error) {
	f.asked = append(f.asked, ids)
	return f.submitted, f.err
}

func TestSyncMarksSubmittedTasksDone(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)), feedItem("b", t0.Add(72*time.Hour)))
	cn := &fakeChangeNotifier{}
	e.sync.SetChangeNotifier(cn)
	e.run(t)

	checker := &fakeChecker{submitted: map[string]bool{"a": true, "new": true}}
	e.sync.SetSubmissionChecker(checker)
	e.src.items = append(e.src.items, feedItem("new", t0.Add(96*time.Hour)))
	e.run(t)

	if got := e.itemByExt(t, "a").Status; got != domain.StatusDone {
		t.Errorf("submitted task status = %s, want done", got)
	}
	if got := e.itemByExt(t, "b").Status; got != domain.StatusOpen {
		t.Errorf("pending task status = %s, want open", got)
	}
	if got := e.itemByExt(t, "new").Status; got != domain.StatusDone {
		t.Errorf("new submitted task status = %s, want done", got)
	}
	if len(cn.calls) != 1 || len(cn.calls[0].Submitted) != 1 || cn.calls[0].Submitted[0].ExternalID != "a" || len(cn.calls[0].New) != 0 {
		t.Fatalf("changes = %+v", cn.calls)
	}

	e.run(t)
	if last := checker.asked[len(checker.asked)-1]; len(last) != 1 || last[0] != "b" {
		t.Errorf("finished tasks must not be checked again: asked %v", last)
	}
	if len(cn.calls) != 1 {
		t.Errorf("an unchanged sync must stay silent: %+v", cn.calls)
	}

	rem, n := newReminders(e)
	e.clk.Advance(30 * time.Hour)
	if _, err := rem.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	for _, d := range n.calls {
		if d.Item.ExternalID == "a" || d.Item.ExternalID == "new" {
			t.Errorf("a submitted task was reminded: %s", d.Item.ExternalID)
		}
	}
}

func TestSyncSurvivesSubmissionCheckFailure(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	e.sync.SetSubmissionChecker(&fakeChecker{err: errors.New("brone down")})
	rep := e.run(t)
	if rep.Added != 1 || e.itemByExt(t, "a").Status != domain.StatusOpen {
		t.Fatalf("sync must succeed without submission data: %+v", rep)
	}
}

type fakeDirectory struct {
	names map[string]string
	err   error
}

func (f fakeDirectory) CourseNames(context.Context) (map[string]string, error) { return f.names, f.err }

func TestSyncUsesCourseNames(t *testing.T) {
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	e.sync.SetCourseDirectory(fakeDirectory{names: map[string]string{"MK": "Basis Data"}})
	e.run(t)
	if got := e.itemByExt(t, "a").Course; got != "Basis Data" {
		t.Errorf("course = %q, want the full name", got)
	}

	e.sync.SetCourseDirectory(fakeDirectory{err: errors.New("brone down")})
	rep := e.run(t)
	if rep.Updated != 1 || e.itemByExt(t, "a").Course != "MK" {
		t.Errorf("without names the code is kept: report=%+v course=%q", rep, e.itemByExt(t, "a").Course)
	}
}
