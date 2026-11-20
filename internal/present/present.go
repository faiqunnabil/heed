package present

import (
	"fmt"
	"strings"
	"time"

	"heed/internal/domain"
	"heed/internal/reminder"
)

type Level int

const (
	LevelInfo Level = iota
	LevelWarn
	LevelUrgent
)

type Field struct {
	Name, Value string
	Inline      bool
}

type Card struct {
	ItemID      int64
	Title       string
	Description string
	URL         string
	Fields      []Field
	Level       Level
}

var (
	dayNames   = [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	zoneNames  = map[string]string{"Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT"}
)

func Duration(d time.Duration) string {
	if d < time.Minute {
		return "kurang dari 1 menit"
	}
	days := int(d / (24 * time.Hour))
	hours := int(d % (24 * time.Hour) / time.Hour)
	mins := int(d % time.Hour / time.Minute)

	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%d hari %d jam", days, hours)
	case days > 0:
		return fmt.Sprintf("%d hari", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%d jam %d menit", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%d jam", hours)
	default:
		return fmt.Sprintf("%d menit", mins)
	}
}

func DueLine(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	zone := zoneNames[loc.String()]
	if zone == "" {
		zone = l.Format("MST")
	}
	return fmt.Sprintf("%s, %d %s %d %02d.%02d %s",
		dayNames[l.Weekday()], l.Day(), monthNames[l.Month()-1], l.Year(), l.Hour(), l.Minute(), zone)
}

func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

func levelFor(remaining time.Duration) Level {
	switch {
	case remaining <= 3*time.Hour:
		return LevelUrgent
	case remaining <= 24*time.Hour:
		return LevelWarn
	default:
		return LevelInfo
	}
}

func ReminderCard(d reminder.Decision, loc *time.Location) Card {
	remaining := d.Remaining()
	var b strings.Builder
	if d.Reason == reminder.ReasonSnoozeEnded {
		b.WriteString("⏰ Penundaan selesai.\n")
	}
	fmt.Fprintf(&b, "**Sisa waktu: %s**\nTenggat: %s", Duration(remaining), DueLine(d.Item.DueAt, loc))
	if desc := strings.TrimSpace(d.Item.Description); desc != "" {
		fmt.Fprintf(&b, "\n\n%s", Truncate(desc, 300))
	}

	c := Card{
		ItemID:      d.Item.ID,
		Title:       Truncate(d.Item.Title, 250),
		Description: b.String(),
		URL:         d.Item.URL,
		Level:       levelFor(remaining),
	}
	if d.Item.Course != "" {
		c.Fields = append(c.Fields, Field{Name: "Mata kuliah", Value: Truncate(d.Item.Course, 200), Inline: true})
	}
	return c
}

func TaskList(items []domain.Item, now time.Time, loc *time.Location) string {
	if len(items) == 0 {
		return "Tidak ada tugas yang menunggu. 🎉"
	}
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "**%d. %s**", i+1, Truncate(it.Title, 120))
		if it.Course != "" {
			fmt.Fprintf(&b, " · %s", Truncate(it.Course, 60))
		}
		fmt.Fprintf(&b, "\n⏳ %s lagi · %s", Duration(it.DueAt.Sub(now)), DueLine(it.DueAt, loc))
	}
	return b.String()
}
