package present_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/present"
)

func TestSetupBanner(t *testing.T) {
	b := present.SetupBanner("https://discord.com/oauth2/authorize?client_id=1", "ABCD-EFGH")
	for _, want := range []string{"not set up yet", "https://discord.com/oauth2/authorize?client_id=1", "/setup code:ABCD-EFGH"} {
		if !strings.Contains(b, want) {
			t.Errorf("banner lacks %q:\n%s", want, b)
		}
	}
}

func TestSetupDoneCard(t *testing.T) {
	if c := present.SetupDoneCard(false, false); c.Title != "✅ Heed is set up" || len(c.Fields) != 1 || !strings.Contains(c.Fields[0].Value, "/connect brone") {
		t.Errorf("first setup = %+v", c)
	}
	if c := present.SetupDoneCard(true, true); c.Title != "✅ Heed moved to this channel" || len(c.Fields) != 0 {
		t.Errorf("move = %+v", c)
	}
}

func TestConnectResultCard(t *testing.T) {
	sh := app.SourceHealth{Source: domain.SourceBrone}
	auth := fmt.Errorf("fetch brone: %w", &ports.SourceError{Kind: ports.ErrSourceAuth, Msg: "brone: HTTP status 403"})
	cases := []struct {
		err   error
		title string
		level present.Level
	}{
		{nil, "✅ Brone connected", present.LevelSuccess},
		{app.ErrInvalidFeedURL, "❌ That doesn't look like a calendar URL", present.LevelError},
		{auth, "❌ Couldn't connect Brone", present.LevelError},
		{fmt.Errorf("%w: %w", app.ErrConnectedSyncFailed, auth), "⚠️ Brone connected, but the first sync failed", present.LevelWarn},
		{errors.New("boom"), "❌ Couldn't connect Brone", present.LevelError},
	}
	for _, c := range cases {
		card := present.ConnectResultCard(domain.SourceBrone, sh, c.err)
		if card.Title != c.title || card.Level != c.level {
			t.Errorf("err %v: card = %q (level %v), want %q (level %v)", c.err, card.Title, card.Level, c.title, c.level)
		}
	}
}

func TestSubmissionsResultCard(t *testing.T) {
	const launch = "https://brone.test/launch"
	ok := present.SubmissionsResultCard(app.SyncReport{Changes: app.SyncChanges{Submitted: []domain.Item{{Title: "LK 09"}}}}, nil, launch)
	if ok.Title != "✅ Submission tracking is on" || ok.Fields[0].Value != "• LK 09" || !strings.Contains(ok.Description, "encrypted") {
		t.Errorf("success = %+v", ok)
	}
	if none := present.SubmissionsResultCard(app.SyncReport{}, nil, launch); !strings.Contains(none.Fields[0].Value, "None") {
		t.Errorf("no submissions = %+v", none)
	}

	auth := &ports.SourceError{Kind: ports.ErrSourceAuth, Msg: "brone: the username or password was not accepted"}
	cases := map[string]error{
		"❌ Nothing to connect":                              app.ErrMissingLogin,
		"❌ Brone didn't accept that login":                  auth,
		"⚠️ Submission tracking is on, but the sync failed": fmt.Errorf("%w: %w", app.ErrConnectedSyncFailed, auth),
		"❌ Couldn't turn on submission tracking":            errors.New("boom"),
	}
	for want, err := range cases {
		if got := present.SubmissionsResultCard(app.SyncReport{}, err, launch).Title; got != want {
			t.Errorf("err %v: title = %q, want %q", err, got, want)
		}
	}
	if c := present.SubmissionsResultCard(app.SyncReport{}, auth, launch); !strings.Contains(c.Description, launch) || !strings.Contains(c.Description, "moodlemobile://token=") {
		t.Errorf("login failure must explain the app sign-in link: %q", c.Description)
	}
}

func TestChangesCardSubmitted(t *testing.T) {
	card := present.ChangesCard(domain.SourceBrone, app.SyncChanges{Submitted: []domain.Item{{Title: "LK 09"}}})
	if len(card.Fields) != 1 || card.Fields[0].Name != "✅ Submitted" || card.Fields[0].Value != "• **LK 09** · reminders stopped" {
		t.Errorf("card = %+v", card)
	}
}
