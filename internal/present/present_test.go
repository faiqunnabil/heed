package present_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"heed/internal/domain"
	"heed/internal/present"
	"heed/internal/reminder"
)

var wib, _ = time.LoadLocation("Asia/Jakarta")

func stamp(t time.Time, style string) string { return fmt.Sprintf("<t:%d:%s>", t.Unix(), style) }

func TestDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "less than a minute"},
		{59 * time.Second, "less than a minute"},
		{time.Minute, "1 minute"},
		{45 * time.Minute, "45 minutes"},
		{time.Hour, "1 hour"},
		{2*time.Hour + 15*time.Minute, "2 hours 15 minutes"},
		{24 * time.Hour, "1 day"},
		{3*24*time.Hour + 5*time.Hour + 59*time.Minute, "3 days 5 hours"},
	}
	for _, c := range cases {
		if got := present.Duration(c.in); got != c.want {
			t.Errorf("Duration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDueLine(t *testing.T) {
	tm := time.Date(2026, 11, 20, 16, 59, 0, 0, time.UTC)
	if got, want := present.DueLine(tm, wib), "Fri, 20 Nov 2026 23:59 WIB"; got != want {
		t.Errorf("DueLine = %q, want %q", got, want)
	}
	makassar, _ := time.LoadLocation("Asia/Makassar")
	if got, want := present.DueLine(tm, makassar), "Sat, 21 Nov 2026 00:59 WITA"; got != want {
		t.Errorf("DueLine = %q, want %q", got, want)
	}
}

func TestTruncate(t *testing.T) {
	if got := present.Truncate("hello", 10); got != "hello" {
		t.Errorf("got %q", got)
	}
	if got := present.Truncate("áéíóúñ", 4); got != "áéí…" {
		t.Errorf("got %q (must cut on rune boundaries)", got)
	}
}

func TestOffsetLabel(t *testing.T) {
	for in, want := range map[time.Duration]string{
		72 * time.Hour:   "3 days before",
		24 * time.Hour:   "1 day before",
		3 * time.Hour:    "3 hours before",
		30 * time.Minute: "30 minutes before",
	} {
		if got := present.OffsetLabel(in); got != want {
			t.Errorf("OffsetLabel(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestReminderCard(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, wib)
	item := domain.Item{ID: 7, Source: domain.SourceBrone, Title: "Lab Report 3", Course: "CIF61233", URL: "https://x.test/a",
		Description: "Upload a PDF\nMax 10 MB", DueAt: now.Add(2 * time.Hour)}

	c := present.ReminderCard(reminder.Decision{At: now, Item: item, Reason: reminder.ReasonOffset, Offset: 3 * time.Hour})
	if c.ItemID != 7 || c.Title != "🔴 Lab Report 3" || c.URL != "https://x.test/a" || c.Footer != "Brone" || !c.Timestamp.Equal(now) {
		t.Errorf("card = %+v", c)
	}
	for _, want := range []string{"**Due " + stamp(item.DueAt, "R") + "**", "> Upload a PDF\n> Max 10 MB"} {
		if !strings.Contains(c.Description, want) {
			t.Errorf("description lacks %q:\n%s", want, c.Description)
		}
	}
	if c.Level != present.LevelUrgent {
		t.Errorf("level = %v, want urgent", c.Level)
	}
	want := []present.Field{
		{Name: "Course", Value: "`CIF61233`", Inline: true},
		{Name: "Deadline", Value: stamp(item.DueAt, "f"), Inline: true},
		{Name: "Reminder", Value: "3 hours before", Inline: true},
	}
	if fmt.Sprint(c.Fields) != fmt.Sprint(want) {
		t.Errorf("fields = %+v, want %+v", c.Fields, want)
	}

	snooze := present.ReminderCard(reminder.Decision{At: now, Item: item, Reason: reminder.ReasonSnoozeEnded})
	if !strings.Contains(snooze.Description, "Snooze ended") || len(snooze.Fields) != 2 {
		t.Errorf("snooze card = %+v", snooze)
	}

	far := item
	far.DueAt = now.Add(100 * time.Hour)
	if c := present.ReminderCard(reminder.Decision{At: now, Item: far}); c.Level != present.LevelInfo || !strings.HasPrefix(c.Title, "🟢") {
		t.Errorf("far card = %v %q", c.Level, c.Title)
	}
	mid := item
	mid.DueAt = now.Add(10 * time.Hour)
	if c := present.ReminderCard(reminder.Decision{At: now, Item: mid}); c.Level != present.LevelWarn || !strings.HasPrefix(c.Title, "🟠") {
		t.Errorf("mid card = %v %q", c.Level, c.Title)
	}
}

func TestActionNote(t *testing.T) {
	until := time.Date(2026, 11, 20, 8, 30, 0, 0, time.UTC)
	cases := map[string]string{
		present.ActionNote(true, false, time.Time{}, wib): "✅ Marked as done",
		present.ActionNote(false, true, time.Time{}, wib): "🙈 Dismissed",
		present.ActionNote(false, false, until, wib):      "⏰ Snoozed until 15:30",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("ActionNote = %q, want %q", got, want)
		}
	}
}

func TestTasksCard(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, wib)
	if c := present.TasksCard("📚 Tasks", nil, false, now); !strings.Contains(c.Description, "Nothing pending") || c.Footer != "" {
		t.Errorf("empty card = %+v", c)
	}

	a := domain.Item{Title: "A", Course: "MK1", URL: "https://x.test/a", DueAt: now.Add(26 * time.Hour)}
	b := domain.Item{Title: "B", DueAt: now.Add(90 * time.Minute)}
	c := present.TasksCard("📚 Tasks", []domain.Item{a, b}, false, now)
	for _, want := range []string{
		"🟡 **[A](https://x.test/a)**\n`MK1` · Due " + stamp(a.DueAt, "R") + " · " + stamp(a.DueAt, "f"),
		"🔴 **B**\nDue " + stamp(b.DueAt, "R"),
	} {
		if !strings.Contains(c.Description, want) {
			t.Errorf("description lacks %q:\n%s", want, c.Description)
		}
	}
	if c.Footer != "2 tasks" {
		t.Errorf("footer = %q", c.Footer)
	}
	if more := present.TasksCard("📚 Tasks", []domain.Item{a}, true, now); more.Footer != "Showing the 1 nearest tasks" {
		t.Errorf("footer = %q", more.Footer)
	}
}
