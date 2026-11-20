package present

import (
	"fmt"
	"strings"
	"time"

	"heed/internal/app"
	"heed/internal/domain"
)

const listedPerSection = 10

var longDayNames = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

func BriefCard(c app.BriefContent, now time.Time, loc *time.Location) Card {
	day := c.Day.In(loc)
	title := fmt.Sprintf("☀️ Brief pagi · %s, %d %s", longDayNames[day.Weekday()], day.Day(), monthNames[day.Month()-1])

	var sections []string
	if len(c.Today) > 0 {
		sections = append(sections, "**Hari ini**\n"+itemLines(c.Today, now, loc))
	}
	if len(c.Upcoming) > 0 {
		sections = append(sections, "**3 hari ke depan**\n"+itemLines(c.Upcoming, now, loc))
	}
	if c.Overdue > 0 {
		sections = append(sections, fmt.Sprintf("⚠️ %d tugas sudah lewat tenggat dan belum ditandai selesai.", c.Overdue))
	}
	if len(sections) == 0 {
		sections = append(sections, "Tidak ada tugas dalam 3 hari ke depan. 🎉")
	}

	level := LevelInfo
	if len(c.Today) > 0 {
		level = LevelWarn
	}
	return Card{Title: title, Description: strings.Join(sections, "\n\n"), Level: level}
}

func itemLines(items []domain.Item, now time.Time, loc *time.Location) string {
	lines := make([]string, 0, min(len(items), listedPerSection)+1)
	for i, it := range items {
		if i == listedPerSection {
			lines = append(lines, fmt.Sprintf("…dan %d lainnya", len(items)-listedPerSection))
			break
		}
		line := "• " + Truncate(it.Title, 100)
		if it.Course != "" {
			line += " · " + Truncate(it.Course, 40)
		}
		line += fmt.Sprintf(" — %s (%s lagi)", DueLine(it.DueAt, loc), Duration(it.DueAt.Sub(now)))
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func ChangesCard(src domain.Source, c app.SyncChanges, now time.Time, loc *time.Location) Card {
	var sections []string
	if len(c.New) > 0 {
		sections = append(sections, "**Tugas baru**\n"+itemLines(c.New, now, loc))
	}
	if len(c.Moved) > 0 {
		lines := make([]string, 0, min(len(c.Moved), listedPerSection)+1)
		for i, m := range c.Moved {
			if i == listedPerSection {
				lines = append(lines, fmt.Sprintf("…dan %d lainnya", len(c.Moved)-listedPerSection))
				break
			}
			direction := "diundur"
			if m.Item.DueAt.Before(m.From) {
				direction = "dimajukan"
			}
			lines = append(lines, fmt.Sprintf("• %s %s: %s → **%s**",
				Truncate(m.Item.Title, 100), direction, DueLine(m.From, loc), DueLine(m.Item.DueAt, loc)))
		}
		sections = append(sections, "**Tenggat berubah**\n"+strings.Join(lines, "\n"))
	}
	return Card{
		Title:       "📌 Pembaruan dari " + SourceName(src),
		Description: strings.Join(sections, "\n\n"),
		Level:       LevelInfo,
	}
}
