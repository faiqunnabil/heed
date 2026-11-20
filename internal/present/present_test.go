package present_test

import (
	"strings"
	"testing"
	"time"

	"ubot/internal/domain"
	"ubot/internal/present"
	"ubot/internal/reminder"
)

var wib, _ = time.LoadLocation("Asia/Jakarta")

func TestDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "kurang dari 1 menit"},
		{59 * time.Second, "kurang dari 1 menit"},
		{time.Minute, "1 menit"},
		{45 * time.Minute, "45 menit"},
		{time.Hour, "1 jam"},
		{2*time.Hour + 15*time.Minute, "2 jam 15 menit"},
		{24 * time.Hour, "1 hari"},
		{3*24*time.Hour + 5*time.Hour + 59*time.Minute, "3 hari 5 jam"},
	}
	for _, c := range cases {
		if got := present.Duration(c.in); got != c.want {
			t.Errorf("Duration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDueLine(t *testing.T) {
	// 2026-11-20 is a Friday.
	tm := time.Date(2026, 11, 20, 16, 59, 0, 0, time.UTC) // 23:59 WIB
	if got, want := present.DueLine(tm, wib), "Jum, 20 Nov 2026 23.59 WIB"; got != want {
		t.Errorf("DueLine = %q, want %q", got, want)
	}
	makassar, _ := time.LoadLocation("Asia/Makassar")
	if got, want := present.DueLine(tm, makassar), "Sab, 21 Nov 2026 00.59 WITA"; got != want {
		t.Errorf("DueLine = %q, want %q", got, want)
	}
}

func TestTruncate(t *testing.T) {
	if got := present.Truncate("halo", 10); got != "halo" {
		t.Errorf("got %q", got)
	}
	if got := present.Truncate("áéíóúñ", 4); got != "áéí…" {
		t.Errorf("got %q (must cut on rune boundaries)", got)
	}
}

func TestReminderCard(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, wib)
	item := domain.Item{ID: 7, Title: "Laporan 3", Course: "Basis Data", URL: "https://x.test/a",
		Description: "Unggah PDF", DueAt: now.Add(2 * time.Hour)}

	c := present.ReminderCard(reminder.Decision{At: now, Item: item, Reason: reminder.ReasonOffset}, wib)
	if c.ItemID != 7 || c.Title != "Laporan 3" || c.URL != "https://x.test/a" {
		t.Errorf("card = %+v", c)
	}
	for _, want := range []string{"Sisa waktu: 2 jam", "Jum, 20 Nov 2026 14.00 WIB", "Unggah PDF"} {
		if !strings.Contains(c.Description, want) {
			t.Errorf("description lacks %q:\n%s", want, c.Description)
		}
	}
	if c.Level != present.LevelUrgent {
		t.Errorf("level = %v, want urgent", c.Level)
	}
	if len(c.Fields) != 1 || c.Fields[0].Value != "Basis Data" {
		t.Errorf("fields = %+v", c.Fields)
	}

	snooze := present.ReminderCard(reminder.Decision{At: now, Item: item, Reason: reminder.ReasonSnoozeEnded}, wib)
	if !strings.Contains(snooze.Description, "Penundaan selesai") {
		t.Errorf("snooze card lacks its marker:\n%s", snooze.Description)
	}

	far := item
	far.DueAt = now.Add(48 * time.Hour)
	if got := present.ReminderCard(reminder.Decision{At: now, Item: far}, wib).Level; got != present.LevelInfo {
		t.Errorf("level = %v, want info", got)
	}
	mid := item
	mid.DueAt = now.Add(10 * time.Hour)
	if got := present.ReminderCard(reminder.Decision{At: now, Item: mid}, wib).Level; got != present.LevelWarn {
		t.Errorf("level = %v, want warn", got)
	}
}

func TestTaskList(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, wib)
	if got := present.TaskList(nil, now, wib); !strings.Contains(got, "Tidak ada tugas") {
		t.Errorf("empty list = %q", got)
	}
	out := present.TaskList([]domain.Item{
		{Title: "A", Course: "MK1", DueAt: now.Add(26 * time.Hour)},
		{Title: "B", DueAt: now.Add(90 * time.Minute)},
	}, now, wib)
	for _, want := range []string{"**1. A** · MK1", "1 hari 2 jam lagi", "**2. B**", "1 jam 30 menit lagi"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
}
