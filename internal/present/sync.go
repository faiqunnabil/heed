package present

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/ports"
)

func SyncHint(src domain.Source, err error) string {
	name := SourceName(src)
	switch {
	case errors.Is(err, ports.ErrSourceAuth):
		return fmt.Sprintf("The %s calendar URL is probably no longer valid. Create a new one in %s (Calendar → Export calendar), then run `heed secret set brone_ical_url`.", name, name)
	case errors.Is(err, ports.ErrSourceNotConfigured):
		return fmt.Sprintf("The %s calendar URL is missing or invalid. Run `heed secret set brone_ical_url`.", name)
	case errors.Is(err, ports.ErrSourceUnavailable):
		return fmt.Sprintf("%s is unreachable right now. Heed will keep retrying automatically.", name)
	default:
		return "Check the Heed logs for details."
	}
}

func SyncFailingCard(src domain.Source, failures int, cause error) Card {
	return Card{
		Title:       "⚠️ " + SourceName(src) + " sync is failing",
		Description: SyncHint(src, cause),
		Fields: []Field{
			{Name: "Failed attempts", Value: fmt.Sprint(failures), Inline: true},
			{Name: "Last error", Value: "```" + Truncate(cause.Error(), 900) + "```"},
		},
		Footer: "You will get one more message when syncing recovers",
		Level:  LevelError,
	}
}

func SyncRecoveredCard(src domain.Source, failures int) Card {
	return Card{
		Title:       "✅ " + SourceName(src) + " sync recovered",
		Description: fmt.Sprintf("Syncing works again after %s.", plural(failures, "failed attempt")),
		Level:       LevelSuccess,
	}
}

func SyncCounts(r ports.SyncRun) string {
	return fmt.Sprintf("%s · %d new · %d updated · %d removed",
		plural(r.Fetched, "item"), r.Added, r.Updated+r.Reopened, r.Removed)
}

func SyncLine(sh app.SourceHealth) string {
	name := "**" + SourceName(sh.Source) + "**"
	switch {
	case !sh.HasRun:
		return "⏳ " + name + " · not synced yet"
	case sh.Last.OK:
		return "✅ " + name + " · " + Relative(sh.Last.At) + "\n" + SyncCounts(sh.Last)
	}
	last := "never succeeded"
	if !sh.LastSuccess.IsZero() {
		last = "last success " + Relative(sh.LastSuccess)
	}
	return fmt.Sprintf("❌ %s · %s in a row · %s\n%s",
		name, plural(sh.FailStreak, "failure"), last, Code(Truncate(sh.Last.Error, 200)))
}

func StatusCard(snap app.HealthSnapshot, open int, version string, loc *time.Location) Card {
	lines := make([]string, 0, len(snap.Sources))
	for _, sh := range snap.Sources {
		lines = append(lines, SyncLine(sh))
	}
	syncs := "⏳ No sync yet"
	if len(lines) > 0 {
		syncs = strings.Join(lines, "\n\n")
	}
	openTasks := "unknown"
	if open >= 0 {
		openTasks = fmt.Sprint(open)
	}
	return Card{
		Title: "📊 Heed status",
		Fields: []Field{
			{Name: "Open tasks", Value: openTasks, Inline: true},
			{Name: "Running since", Value: Relative(snap.StartedAt), Inline: true},
			{Name: "Time zone", Value: Code(loc.String()), Inline: true},
			{Name: "Sync", Value: syncs},
		},
		Footer: "Heed " + version,
		Level:  LevelInfo,
	}
}

func SyncResultCard(sh app.SourceHealth, runErr error, recent bool) Card {
	switch {
	case recent:
		return Card{Title: "✅ Already up to date", Description: SyncLine(sh), Footer: "Synced less than a minute ago", Level: LevelSuccess}
	case runErr != nil:
		c := Card{Title: "❌ Sync failed", Description: SyncHint(sh.Source, runErr), Level: LevelError}
		if sh.HasRun {
			c.Fields = []Field{{Name: "Details", Value: SyncLine(sh)}}
		}
		return c
	}
	return Card{Title: "✅ Sync complete", Description: SyncLine(sh), Level: LevelSuccess}
}
