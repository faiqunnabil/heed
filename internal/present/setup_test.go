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
