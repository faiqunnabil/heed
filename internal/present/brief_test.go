package present_test

import (
	"strings"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/present"
)

func item(title string, due time.Time) domain.Item {
	return domain.Item{Title: title, Course: "CIF61233", DueAt: due}
}

func TestBriefCard(t *testing.T) {
	now := time.Date(2026, 11, 21, 6, 30, 0, 0, jakarta)
	c := app.BriefContent{
		Day:      time.Date(2026, 11, 21, 0, 0, 0, 0, jakarta),
		Today:    []domain.Item{item("LK 10", now.Add(5*time.Hour))},
		Upcoming: []domain.Item{item("LK 11", now.Add(30*time.Hour))},
		Overdue:  2,
	}
	card := present.BriefCard(c, now, jakarta)
	if card.Title != "☀️ Brief pagi · Sabtu, 21 Nov" {
		t.Errorf("title = %q", card.Title)
	}
	for _, want := range []string{"**Hari ini**", "LK 10 · CIF61233", "5 jam lagi", "**3 hari ke depan**", "LK 11", "2 tugas sudah lewat tenggat"} {
		if !strings.Contains(card.Description, want) {
			t.Errorf("description does not contain %q:\n%s", want, card.Description)
		}
	}
	if card.Level != present.LevelWarn {
		t.Errorf("level = %v", card.Level)
	}

	empty := present.BriefCard(app.BriefContent{Day: c.Day}, now, jakarta)
	if !strings.Contains(empty.Description, "Tidak ada tugas") {
		t.Errorf("empty brief = %q", empty.Description)
	}
}

func TestBriefCardTruncatesLongLists(t *testing.T) {
	now := time.Date(2026, 11, 21, 6, 30, 0, 0, jakarta)
	var items []domain.Item
	for range 13 {
		items = append(items, item("Tugas", now.Add(time.Hour)))
	}
	card := present.BriefCard(app.BriefContent{Day: now, Today: items}, now, jakarta)
	if strings.Count(card.Description, "• ") != 10 || !strings.Contains(card.Description, "…dan 3 lainnya") {
		t.Errorf("description:\n%s", card.Description)
	}
}
