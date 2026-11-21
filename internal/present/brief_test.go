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
	today := item("LK 10", now.Add(5*time.Hour))
	c := app.BriefContent{
		Day:      time.Date(2026, 11, 21, 0, 0, 0, 0, jakarta),
		Today:    []domain.Item{today},
		Upcoming: []domain.Item{item("LK 11", now.Add(30*time.Hour)), item("LK 12", now.Add(50*time.Hour))},
		Overdue:  2,
	}
	card := present.BriefCard(c, now, jakarta)
	if card.Title != "☀️ Good morning · Saturday, 21 Nov" {
		t.Errorf("title = %q", card.Title)
	}
	if want := "You have **1 task** due today, **2 tasks** in the next 3 days and **2 tasks** overdue."; card.Description != want {
		t.Errorf("description = %q, want %q", card.Description, want)
	}
	if len(card.Fields) != 3 || card.Fields[0].Name != "📌 Today" || card.Fields[1].Name != "🗓️ Next 3 days" || card.Fields[2].Name != "⚠️ Overdue" {
		t.Fatalf("fields = %+v", card.Fields)
	}
	if want := "• **LK 10** · `CIF61233` · " + stamp(today.DueAt, "R"); card.Fields[0].Value != want {
		t.Errorf("today = %q, want %q", card.Fields[0].Value, want)
	}
	if card.Level != present.LevelWarn {
		t.Errorf("level = %v", card.Level)
	}

	empty := present.BriefCard(app.BriefContent{Day: c.Day}, now, jakarta)
	if !strings.Contains(empty.Description, "Nothing due") || len(empty.Fields) != 0 {
		t.Errorf("empty brief = %+v", empty)
	}
}

func TestBriefCardTruncatesLongLists(t *testing.T) {
	now := time.Date(2026, 11, 21, 6, 30, 0, 0, jakarta)
	var items []domain.Item
	for range 13 {
		items = append(items, item("Task", now.Add(time.Hour)))
	}
	card := present.BriefCard(app.BriefContent{Day: now, Today: items}, now, jakarta)
	v := card.Fields[0].Value
	if strings.Count(v, "• ") != 10 || !strings.Contains(v, "*…and 3 more*") {
		t.Errorf("field:\n%s", v)
	}
}

func TestChangesCard(t *testing.T) {
	from := time.Date(2026, 11, 25, 23, 59, 0, 0, jakarta)
	quiz := item("Quiz 3", from.Add(-48*time.Hour))
	c := app.SyncChanges{
		New: []domain.Item{quiz},
		Moved: []app.DeadlineChange{
			{Item: item("Project", from.Add(48*time.Hour)), From: from},
			{Item: item("Report", from.Add(-24*time.Hour)), From: from},
		},
	}
	card := present.ChangesCard(domain.SourceBrone, c)
	if card.Title != "📌 Updates from Brone" || len(card.Fields) != 2 {
		t.Fatalf("card = %+v", card)
	}
	if want := "• **Quiz 3** · `CIF61233` · due " + stamp(quiz.DueAt, "f"); card.Fields[0].Value != want {
		t.Errorf("new = %q, want %q", card.Fields[0].Value, want)
	}
	for _, want := range []string{
		"• **Project** postponed · ~~" + stamp(from, "f") + "~~ → " + stamp(from.Add(48*time.Hour), "f"),
		"• **Report** moved earlier",
	} {
		if !strings.Contains(card.Fields[1].Value, want) {
			t.Errorf("moved lacks %q:\n%s", want, card.Fields[1].Value)
		}
	}
}
