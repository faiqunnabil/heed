package present_test

import (
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/present"
	"heed/internal/reminder"
)

var jakarta, _ = time.LoadLocation("Asia/Jakarta")

func TestSettingsView(t *testing.T) {
	s := app.Settings{
		Offsets:      []time.Duration{72 * time.Hour, 3 * time.Hour},
		Quiet:        reminder.QuietHours{Enabled: true, Start: 23 * time.Hour, End: 6 * time.Hour},
		Location:     jakarta,
		BriefEnabled: true,
		BriefAt:      6*time.Hour + 30*time.Minute,
		Mention:      true,
		Overridden:   map[string]bool{app.KeyOffsets: true},
	}
	got := map[string]string{}
	for _, f := range present.SettingsView(s) {
		got[f.Name] = f.Value
	}
	want := map[string]string{
		"Pengingat":         "3d, 3h",
		"Jam tenang":        "23:00-06:00 (bawaan)",
		"Brief pagi":        "06:30 (bawaan)",
		"Brief saat kosong": "nonaktif (bawaan)",
		"Mention pemilik":   "aktif (bawaan)",
		"Zona waktu":        "Asia/Jakarta",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}
