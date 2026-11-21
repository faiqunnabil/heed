package present_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/present"
)

func sourceErr(kind error) error {
	return fmt.Errorf("fetch brone: %w", &ports.SourceError{Kind: kind, Msg: "brone: HTTP status 403"})
}

func TestSyncHint(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{sourceErr(ports.ErrSourceAuth), "create a new one"},
		{sourceErr(ports.ErrSourceNotConfigured), "missing or invalid"},
		{sourceErr(ports.ErrSourceUnavailable), "keep retrying"},
		{errors.New("disk full"), "Heed logs"},
	}
	for _, c := range cases {
		if got := present.SyncHint(domain.SourceBrone, c.err); !strings.Contains(strings.ToLower(got), strings.ToLower(c.want)) {
			t.Errorf("SyncHint(%v) = %q, want it to contain %q", c.err, got, c.want)
		}
	}
}

func TestSyncAlertCards(t *testing.T) {
	failing := present.SyncFailingCard(domain.SourceBrone, 3, sourceErr(ports.ErrSourceAuth))
	if failing.Title != "⚠️ Brone sync is failing" || failing.Level != present.LevelError {
		t.Errorf("failing = %+v", failing)
	}
	if failing.Fields[0].Value != "3" || !strings.Contains(failing.Fields[1].Value, "HTTP status 403") {
		t.Errorf("failing fields = %+v", failing.Fields)
	}

	recovered := present.SyncRecoveredCard(domain.SourceBrone, 4)
	if recovered.Title != "✅ Brone sync recovered" || !strings.Contains(recovered.Description, "4 failed attempts") {
		t.Errorf("recovered = %+v", recovered)
	}
}

func TestSyncLine(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	ok := app.SourceHealth{Source: domain.SourceBrone, HasRun: true,
		Last: ports.SyncRun{At: at, OK: true, Fetched: 24, Added: 2, Updated: 1, Reopened: 1}}
	if want := "✅ **Brone** · " + stamp(at, "R") + "\n24 items · 2 new · 2 updated · 0 removed"; present.SyncLine(ok) != want {
		t.Errorf("ok line = %q, want %q", present.SyncLine(ok), want)
	}

	failing := app.SourceHealth{Source: domain.SourceBrone, HasRun: true, FailStreak: 2, LastSuccess: at,
		Last: ports.SyncRun{At: at.Add(time.Hour), Error: "fetch brone: boom"}}
	if want := "❌ **Brone** · 2 failures in a row · last success " + stamp(at, "R") + "\n`fetch brone: boom`"; present.SyncLine(failing) != want {
		t.Errorf("failing line = %q, want %q", present.SyncLine(failing), want)
	}

	if got := present.SyncLine(app.SourceHealth{Source: domain.SourceBrone}); got != "⏳ **Brone** · not synced yet" {
		t.Errorf("empty line = %q", got)
	}
}

func TestSyncResultCard(t *testing.T) {
	sh := app.SourceHealth{Source: domain.SourceBrone, HasRun: true, Last: ports.SyncRun{OK: true}}
	if c := present.SyncResultCard(sh, nil, true); c.Title != "✅ Already up to date" {
		t.Errorf("recent = %+v", c)
	}
	if c := present.SyncResultCard(sh, nil, false); c.Title != "✅ Sync complete" || c.Level != present.LevelSuccess {
		t.Errorf("ok = %+v", c)
	}
	if c := present.SyncResultCard(sh, sourceErr(ports.ErrSourceUnavailable), false); c.Title != "❌ Sync failed" || len(c.Fields) != 1 {
		t.Errorf("failed = %+v", c)
	}
}

func TestStatusCard(t *testing.T) {
	started := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	card := present.StatusCard(app.HealthSnapshot{StartedAt: started}, 18, "v1.0.0", jakarta)
	got := map[string]string{}
	for _, f := range card.Fields {
		got[f.Name] = f.Value
	}
	if got["Open tasks"] != "18" || got["Running since"] != stamp(started, "R") || got["Time zone"] != "`Asia/Jakarta`" || got["Sync"] != "⏳ No sync yet" {
		t.Errorf("fields = %v", got)
	}
	if card.Footer != "Heed v1.0.0" {
		t.Errorf("footer = %q", card.Footer)
	}
}
