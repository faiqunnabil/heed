package present

import (
	"fmt"
	"strings"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
)

const listedPerSection = 10

func BriefCard(c app.BriefContent, now time.Time, loc *time.Location) Card {
	day := c.Day.In(loc)
	card := Card{
		Title: fmt.Sprintf("☀️ Good morning · %s, %d %s", day.Weekday(), day.Day(), monthNames[day.Month()-1]),
		Level: LevelInfo,
	}

	var summary []string
	if n := len(c.Today); n > 0 {
		summary = append(summary, "**"+plural(n, "task")+"** due today")
		card.Level = LevelWarn
	}
	if n := len(c.Upcoming); n > 0 {
		summary = append(summary, "**"+plural(n, "task")+"** in the next 3 days")
	}
	if c.Overdue > 0 {
		summary = append(summary, "**"+plural(c.Overdue, "task")+"** overdue")
	}
	if len(summary) == 0 {
		card.Description = "Nothing due in the next 3 days. Enjoy the free time. 🎉"
		return card
	}
	card.Description = "You have " + joinList(summary) + "."

	if len(c.Today) > 0 {
		card.Fields = append(card.Fields, Field{Name: "📌 Today", Value: briefLines(c.Today)})
	}
	if len(c.Upcoming) > 0 {
		card.Fields = append(card.Fields, Field{Name: "🗓️ Next 3 days", Value: briefLines(c.Upcoming)})
	}
	if c.Overdue > 0 {
		card.Fields = append(card.Fields, Field{Name: "⚠️ Overdue", Value: "Use `/tasks` to review them, or mark them done from their reminders."})
	}
	card.Footer = "Use /tasks for the full list"
	return card
}

func briefLines(items []domain.Item) string {
	return listLines(items, func(it domain.Item) string {
		line := "• **" + Truncate(it.Title, 70) + "**"
		if it.Course != "" {
			line += " · " + Code(Truncate(it.Course, 20))
		}
		return line + " · " + Relative(it.DueAt)
	})
}

func listLines[T any](items []T, line func(T) string) string {
	lines := make([]string, 0, min(len(items), listedPerSection)+1)
	for i, it := range items {
		if i == listedPerSection {
			lines = append(lines, fmt.Sprintf("*…and %d more*", len(items)-listedPerSection))
			break
		}
		lines = append(lines, line(it))
	}
	return Truncate(strings.Join(lines, "\n"), 1024)
}

func joinList(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func ChangesCard(src domain.Source, c app.SyncChanges) Card {
	card := Card{Title: "📌 Updates from " + SourceName(src), Level: LevelInfo}
	if len(c.New) > 0 {
		card.Fields = append(card.Fields, Field{
			Name: "🆕 New tasks",
			Value: listLines(c.New, func(it domain.Item) string {
				line := "• **" + Truncate(it.Title, 70) + "**"
				if it.Course != "" {
					line += " · " + Code(Truncate(it.Course, 20))
				}
				return line + " · due " + When(it.DueAt)
			}),
		})
	}
	if len(c.Moved) > 0 {
		card.Fields = append(card.Fields, Field{
			Name: "📅 Deadline changes",
			Value: listLines(c.Moved, func(m app.DeadlineChange) string {
				verb := "postponed"
				if m.Item.DueAt.Before(m.From) {
					verb = "moved earlier"
				}
				return fmt.Sprintf("• **%s** %s · ~~%s~~ → %s",
					Truncate(m.Item.Title, 70), verb, When(m.From), When(m.Item.DueAt))
			}),
		})
	}
	if len(c.Submitted) > 0 {
		card.Fields = append(card.Fields, Field{
			Name: "✅ Submitted",
			Value: listLines(c.Submitted, func(it domain.Item) string {
				return "• **" + Truncate(it.Title, 70) + "** · reminders stopped"
			}),
		})
	}
	card.Footer = "Reminders follow these changes automatically"
	return card
}
