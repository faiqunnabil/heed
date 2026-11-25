package present

import (
	"errors"
	"strings"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/ports"
)

const NotSetUp = "👋 Heed isn't set up yet. Run `/setup` with the code from the Heed logs, in the channel Heed should use."

func SetupBanner(invite, code string) string {
	lines := []string{
		"",
		"  Heed is running but not set up yet.",
		"",
		"  1. Invite the bot to your server:",
		"     " + invite,
		"  2. Create a private channel and add the bot to it.",
		"  3. In that channel, run:  /setup code:" + code,
		"",
	}
	rule := strings.Repeat("─", 72)
	return rule + "\n" + strings.Join(lines, "\n") + "\n" + rule + "\n"
}

func SetupDoneCard(moved, connected bool) Card {
	c := Card{
		Title:       "✅ Heed is set up",
		Description: "This channel now receives your reminders, morning briefs, and updates. Only you can use Heed's commands.",
		Level:       LevelSuccess,
	}
	if moved {
		c.Title = "✅ Heed moved to this channel"
		c.Description = "Reminders, morning briefs, and updates will be posted here from now on."
	}
	if !connected {
		c.Fields = []Field{{Name: "Next step", Value: "Run `/connect brone` to link your Brone calendar."}}
	}
	return c
}

const (
	SetupWrongCode   = "❌ That setup code is not valid. The current code is shown in the Heed logs (`docker compose logs heed`)."
	SetupTaken       = "🔒 Heed is already set up for someone else."
	SetupSameChannel = "✅ Heed already uses this channel."
	SetupFixed       = "⚙️ Heed's channel and owner are set through `HEED_DISCORD_CHANNEL_ID` and `HEED_DISCORD_OWNER_ID`. Remove them to manage the channel with `/setup`."
	SetupNeedsGuild  = "❌ Run `/setup` in a server channel, not in a direct message."
)

func ConnectResultCard(src domain.Source, sh app.SourceHealth, err error) Card {
	name := SourceName(src)
	switch {
	case err == nil:
		c := Card{
			Title:       "✅ " + name + " connected",
			Description: "Your calendar URL is stored encrypted and was never posted in this channel.",
			Level:       LevelSuccess,
		}
		if sh.HasRun {
			c.Fields = []Field{{Name: "First sync", Value: SyncLine(sh)}}
		}
		return c
	case errors.Is(err, app.ErrConnectedSyncFailed):
		return Card{
			Title:       "⚠️ " + name + " connected, but the first sync failed",
			Description: SyncHint(src, err),
			Footer:      "Heed will retry automatically",
			Level:       LevelWarn,
		}
	case errors.Is(err, app.ErrInvalidFeedURL):
		return Card{
			Title:       "❌ That doesn't look like a calendar URL",
			Description: "In " + name + ", open **Calendar → Export calendar**, choose **All events** and **Recent and next 60 days**, then copy the URL from **Get calendar URL**.",
			Level:       LevelError,
		}
	}
	return Card{
		Title:       "❌ Couldn't connect " + name,
		Description: SyncHint(src, err),
		Footer:      "Nothing was saved",
		Level:       LevelError,
	}
}

func SubmissionsResultCard(rep app.SyncReport, err error, launchURL string) Card {
	switch {
	case err == nil:
		c := Card{
			Title:       "✅ Submission tracking is on",
			Description: "Heed checks Brone on every sync and stops reminding you about tasks you have submitted. Your Brone key is stored encrypted and only used to read submission status.",
			Level:       LevelSuccess,
		}
		value := "None of your open tasks are submitted yet."
		if n := len(rep.Changes.Submitted); n > 0 {
			value = listLines(rep.Changes.Submitted, func(it domain.Item) string { return "• " + Truncate(it.Title, 80) })
		}
		c.Fields = []Field{{Name: "Already submitted", Value: value}}
		return c
	case errors.Is(err, app.ErrMissingLogin):
		return Card{
			Title:       "❌ Nothing to connect",
			Description: "Fill in your UB username and password, or paste a Brone mobile key.",
			Level:       LevelError,
		}
	case errors.Is(err, app.ErrConnectedSyncFailed):
		return Card{
			Title:       "⚠️ Submission tracking is on, but the sync failed",
			Description: SyncHint(domain.SourceBrone, err),
			Footer:      "Heed will retry automatically",
			Level:       LevelWarn,
		}
	case errors.Is(err, ports.ErrSourceAuth):
		return Card{
			Title: "❌ Brone didn't accept that login",
			Description: "Brone signs most students in through UB SSO, which this form can't use. Get a Brone key through the app sign-in instead:\n" +
				"1. Open this link in your browser and sign in with UB SSO: " + launchURL + "\n" +
				"2. Your browser then shows an address starting with `moodlemobile://token=`. In Firefox or Zen it appears on an error page; in Chrome or Edge, open DevTools (F12) → **Network** before signing in, then copy the **Location** header of the `launch.php` request.\n" +
				"3. Run `/connect submissions` again and paste that whole address into the key field.",
			Footer: "Nothing was saved",
			Level:  LevelError,
		}
	}
	return Card{
		Title:       "❌ Couldn't turn on submission tracking",
		Description: SyncHint(domain.SourceBrone, err),
		Footer:      "Nothing was saved",
		Level:       LevelError,
	}
}
