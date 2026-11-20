package present

import (
	"strings"

	"heed/internal/app"
	"heed/internal/config"
)

func SettingsView(s app.Settings) []Field {
	source := func(key string) string {
		if s.Overridden[key] {
			return ""
		}
		return " (bawaan)"
	}
	onOff := func(b bool) string {
		if b {
			return "aktif"
		}
		return "nonaktif"
	}
	brief := "nonaktif"
	if s.BriefEnabled {
		brief = config.FormatClock(s.BriefAt)
	}
	quiet := "nonaktif"
	if s.Quiet.Enabled {
		quiet = config.FormatQuietHours(s.Quiet)
	}
	return []Field{
		{Name: "Pengingat", Value: strings.ReplaceAll(config.FormatOffsets(s.Offsets), ",", ", ") + source(app.KeyOffsets), Inline: true},
		{Name: "Jam tenang", Value: quiet + source(app.KeyQuietHours), Inline: true},
		{Name: "Brief pagi", Value: brief + source(app.KeyBriefTime), Inline: true},
		{Name: "Brief saat kosong", Value: onOff(s.BriefAlways) + source(app.KeyBriefAlways), Inline: true},
		{Name: "Mention pemilik", Value: onOff(s.Mention) + source(app.KeyMention), Inline: true},
		{Name: "Zona waktu", Value: s.Location.String(), Inline: true},
	}
}

func SettingExample(key string) string {
	switch key {
	case app.KeyOffsets:
		return "Contoh: `3d,1d,3h` (d = hari, h = jam, m = menit, maksimal 30 hari)."
	case app.KeyQuietHours:
		return "Contoh: `23:00-06:00`, atau `off`."
	case app.KeyBriefTime:
		return "Contoh: `06:30`, atau `off`."
	}
	return ""
}
