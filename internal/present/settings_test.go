package present_test

import (
	"strings"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/present"
	"heed/internal/reminder"
)

var jakarta, _ = time.LoadLocation("Asia/Jakarta")

func TestSettingsCard(t *testing.T) {
	s := app.Settings{
		Offsets:      []time.Duration{72 * time.Hour, 3 * time.Hour},
		Quiet:        reminder.QuietHours{Enabled: true, Start: 23 * time.Hour, End: 6 * time.Hour},
		Location:     jakarta,
		BriefEnabled: true,
		BriefAt:      6*time.Hour + 30*time.Minute,
		Mention:      true,
		Overridden:   map[string]bool{app.KeyOffsets: true},
	}
	card := present.SettingsCard("⚙️ Settings", s)
	got := map[string]string{}
	for _, f := range card.Fields {
		got[f.Name] = f.Value
	}
	want := map[string]string{
		"⏰ Reminders":        "`3d, 3h`",
		"🌙 Quiet hours":      "`23:00-06:00` *default*",
		"☀️ Morning brief":   "`06:30` *default*",
		"📭 Brief when empty": "`off` *default*",
		"🔔 Mentions":         "`on` *default*",
		"🌏 Time zone":        "`Asia/Jakarta`",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if card.Title != "⚙️ Settings" || card.Footer == "" {
		t.Errorf("card = %+v", card)
	}
}

func TestHelpCard(t *testing.T) {
	card := present.HelpCard(map[string][]present.CommandHelp{
		"📚 Tasks": {{Name: "tasks", Description: "upcoming tasks"}},
	}, []string{"📚 Tasks"}, "v1.0.0")
	if card.Fields[0].Name != "📚 Tasks" || card.Fields[0].Value != "`/tasks` upcoming tasks" {
		t.Errorf("fields = %+v", card.Fields)
	}
	if card.Footer != "Heed v1.0.0" || !strings.Contains(card.Fields[len(card.Fields)-1].Value, "Brone") {
		t.Errorf("card = %+v", card)
	}
}
