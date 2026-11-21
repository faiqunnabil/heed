package present

import (
	"strings"

	"heed/internal/app"
	"heed/internal/config"
)

func SettingsCard(title string, s app.Settings) Card {
	value := func(v, key string) string {
		if s.Overridden[key] {
			return Code(v)
		}
		return Code(v) + " *default*"
	}
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	brief := "off"
	if s.BriefEnabled {
		brief = config.FormatClock(s.BriefAt)
	}
	return Card{
		Title: title,
		Fields: []Field{
			{Name: "⏰ Reminders", Value: value(strings.ReplaceAll(config.FormatOffsets(s.Offsets), ",", ", "), app.KeyOffsets), Inline: true},
			{Name: "🌙 Quiet hours", Value: value(config.FormatQuietHours(s.Quiet), app.KeyQuietHours), Inline: true},
			{Name: "☀️ Morning brief", Value: value(brief, app.KeyBriefTime), Inline: true},
			{Name: "📭 Brief when empty", Value: value(onOff(s.BriefAlways), app.KeyBriefAlways), Inline: true},
			{Name: "🔔 Mentions", Value: value(onOff(s.Mention), app.KeyMention), Inline: true},
			{Name: "🌏 Time zone", Value: Code(s.Location.String()), Inline: true},
		},
		Footer: "Changes apply immediately, no restart needed",
		Level:  LevelInfo,
	}
}

func SettingExample(key string) string {
	switch key {
	case app.KeyOffsets:
		return "Example: `3d,1d,3h` (d = days, h = hours, m = minutes, up to 30 days)."
	case app.KeyQuietHours:
		return "Example: `23:00-06:00`, or `off`."
	case app.KeyBriefTime:
		return "Example: `06:30`, or `off`."
	}
	return ""
}

type CommandHelp struct {
	Name        string
	Description string
}

func HelpCard(groups map[string][]CommandHelp, order []string, version string) Card {
	c := Card{
		Title:       "📖 Heed commands",
		Description: "Your academic assistant for Brone deadlines. Replies to commands are only visible to you.",
		Footer:      "Heed " + version,
		Level:       LevelInfo,
	}
	for _, group := range order {
		lines := make([]string, 0, len(groups[group]))
		for _, cmd := range groups[group] {
			lines = append(lines, "`/"+cmd.Name+"` "+cmd.Description)
		}
		c.Fields = append(c.Fields, Field{Name: group, Value: strings.Join(lines, "\n")})
	}
	c.Fields = append(c.Fields, Field{Name: "🔌 Data sources", Value: "✅ Brone\n🕒 Google Calendar (coming soon)\n🕒 Class schedule and attendance (coming soon)"})
	return c
}
