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
	LevelSuccess
	LevelError
	LevelMuted
)

type Field struct {
	Name, Value string
	Inline      bool
}

type Card struct {
	ItemID      int64
	Title       string
	URL         string
	Description string
	Fields      []Field
	Footer      string
	Level       Level
	Timestamp   time.Time
}

var (
	dayNames   = [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	zoneNames  = map[string]string{"Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT"}
)

func Duration(d time.Duration) string {
	if d < time.Minute {
		return "less than a minute"
	}
	days := int(d / (24 * time.Hour))
	hours := int(d % (24 * time.Hour) / time.Hour)
	mins := int(d % time.Hour / time.Minute)

	switch {
	case days > 0 && hours > 0:
		return plural(days, "day") + " " + plural(hours, "hour")
	case days > 0:
		return plural(days, "day")
	case hours > 0 && mins > 0:
		return plural(hours, "hour") + " " + plural(mins, "minute")
	case hours > 0:
		return plural(hours, "hour")
	default:
		return plural(mins, "minute")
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
	return fmt.Sprintf("%s, %d %s %d %02d:%02d %s",
		dayNames[l.Weekday()], l.Day(), monthNames[l.Month()-1], l.Year(), l.Hour(), l.Minute(), zone)
}

func Relative(t time.Time) string { return fmt.Sprintf("<t:%d:R>", t.Unix()) }

func When(t time.Time) string { return fmt.Sprintf("<t:%d:f>", t.Unix()) }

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

func Code(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "'") + "`"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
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

func urgencyMark(remaining time.Duration) string {
	switch {
	case remaining <= 3*time.Hour:
		return "🔴"
	case remaining <= 24*time.Hour:
		return "🟠"
	case remaining <= 84*time.Hour:
		return "🟡"
	default:
		return "🟢"
	}
}

func OffsetLabel(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0:
		return plural(int(d/(24*time.Hour)), "day") + " before"
	case d%time.Hour == 0:
		return plural(int(d/time.Hour), "hour") + " before"
	default:
		return plural(int(d/time.Minute), "minute") + " before"
	}
}

func ReminderCard(d reminder.Decision) Card {
	remaining := d.Remaining()
	lead := "⏰ **Due " + Relative(d.Item.DueAt) + "**"
	if d.Reason == reminder.ReasonSnoozeEnded {
		lead = "🔔 **Snooze ended** · due " + Relative(d.Item.DueAt)
	}
	desc := lead
	if text := strings.TrimSpace(d.Item.Description); text != "" {
		desc += "\n\n> " + strings.ReplaceAll(Truncate(text, 280), "\n", "\n> ")
	}

	c := Card{
		ItemID:      d.Item.ID,
		Title:       urgencyMark(remaining) + " " + Truncate(d.Item.Title, 240),
		URL:         d.Item.URL,
		Description: desc,
		Level:       levelFor(remaining),
		Timestamp:   d.At,
	}
	if d.Item.Course != "" {
		c.Fields = append(c.Fields, Field{Name: "Course", Value: Code(Truncate(d.Item.Course, 60)), Inline: true})
	}
	c.Fields = append(c.Fields, Field{Name: "Deadline", Value: When(d.Item.DueAt), Inline: true})
	if d.Reason == reminder.ReasonOffset {
		c.Fields = append(c.Fields, Field{Name: "Reminder", Value: OffsetLabel(d.Offset), Inline: true})
	}
	c.Footer = SourceName(d.Item.Source)
	return c
}

func ActionNote(done, dismissed bool, snoozedUntil time.Time, loc *time.Location) string {
	switch {
	case done:
		return "✅ Marked as done"
	case dismissed:
		return "🙈 Dismissed"
	default:
		return "⏰ Snoozed until " + snoozedUntil.In(loc).Format("15:04")
	}
}

func taskLine(it domain.Item, now time.Time) string {
	line := urgencyMark(it.DueAt.Sub(now)) + " **" + Truncate(it.Title, 90) + "**"
	if it.URL != "" {
		line = urgencyMark(it.DueAt.Sub(now)) + " **[" + Truncate(it.Title, 90) + "](" + it.URL + ")**"
	}
	meta := "Due " + Relative(it.DueAt) + " · " + When(it.DueAt)
	if it.Course != "" {
		meta = Code(Truncate(it.Course, 40)) + " · " + meta
	}
	return line + "\n" + meta
}

func TasksCard(title string, items []domain.Item, more bool, now time.Time) Card {
	c := Card{Title: title, Level: LevelInfo}
	if len(items) == 0 {
		c.Description = "Nothing pending. Enjoy the free time. 🎉"
		return c
	}
	lines := make([]string, len(items))
	for i, it := range items {
		lines[i] = taskLine(it, now)
	}
	c.Description = strings.Join(lines, "\n\n")
	c.Footer = plural(len(items), "task")
	if more {
		c.Footer = fmt.Sprintf("Showing the %d nearest tasks", len(items))
	}
	return c
}

func SourceName(s domain.Source) string {
	if s == domain.SourceBrone {
		return "Brone"
	}
	return string(s)
}
