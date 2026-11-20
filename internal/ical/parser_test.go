package ical_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"ubot/internal/ical"
)

var wib = time.FixedZone("WIB", 7*3600)

// fixture is a SYNTHETIC calendar written for these tests. It imitates the
// shape of a Moodle export (UTC deadlines, CATEGORIES with the course) but
// contains no real data.
func fixture() string {
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//synthetic//ubot tests//EN",
		"BEGIN:VTIMEZONE",
		"TZID:Asia/Jakarta",
		"BEGIN:STANDARD",
		"DTSTART:19700101T000000",
		"TZOFFSETFROM:+0700",
		"TZOFFSETTO:+0700",
		"END:STANDARD",
		"END:VTIMEZONE",
		"BEGIN:VEVENT",
		"UID:1001@lms.example.test",
		"SUMMARY:Laporan praktikum basis data minggu ke-",
		" 5 is due",
		`DESCRIPTION:Kumpulkan laporan\, sertakan kode.\nBatas: tengah malam.`,
		"DTSTART:20261125T165900Z",
		"DTEND:20261125T165900Z",
		"CATEGORIES:Basis Data",
		"BEGIN:VALARM",
		"ACTION:DISPLAY",
		"DESCRIPTION:alarm text must be ignored",
		"TRIGGER:-PT1H",
		"END:VALARM",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:1002@lms.example.test",
		"SUMMARY:Kuis 2 closes",
		"DTSTART;TZID=Asia/Jakarta:20261126T235900",
		"STATUS:CONFIRMED",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:1003@lms.example.test",
		"SUMMARY:Libur kampus",
		"DTSTART;VALUE=DATE:20261127",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"SUMMARY:Event tanpa UID",
		"DTSTART:20261128T010000Z",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:1005@lms.example.test",
		"SUMMARY:Tanggal rusak",
		"DTSTART:bukan-tanggal",
		"END:VEVENT",
		"END:VCALENDAR",
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

func TestParse(t *testing.T) {
	res, err := ical.Parse(strings.NewReader(fixture()), wib)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 3 {
		t.Fatalf("events = %d, want 3: %+v", len(res.Events), res.Events)
	}
	if res.Skipped != 2 {
		t.Errorf("skipped = %d, want 2 (no UID, bad date)", res.Skipped)
	}

	a := res.Events[0]
	if a.UID != "1001@lms.example.test" {
		t.Errorf("UID = %q", a.UID)
	}
	if a.Summary != "Laporan praktikum basis data minggu ke-5 is due" {
		t.Errorf("folded summary = %q", a.Summary)
	}
	if a.Description != "Kumpulkan laporan, sertakan kode.\nBatas: tengah malam." {
		t.Errorf("description = %q", a.Description)
	}
	if want := time.Date(2026, 11, 25, 16, 59, 0, 0, time.UTC); !a.Start.Equal(want) {
		t.Errorf("start = %v, want %v", a.Start, want)
	}
	if len(a.Categories) != 1 || a.Categories[0] != "Basis Data" {
		t.Errorf("categories = %v", a.Categories)
	}
	if strings.Contains(a.Description, "alarm") {
		t.Error("VALARM properties leaked into the event")
	}

	b := res.Events[1]
	if want := time.Date(2026, 11, 26, 23, 59, 0, 0, wib); !b.Start.Equal(want) {
		t.Errorf("TZID start = %v, want %v", b.Start, want)
	}
	if b.AllDay || b.Status != "CONFIRMED" {
		t.Errorf("event b = %+v", b)
	}
	if !b.End.Equal(b.Start) {
		t.Errorf("missing DTEND must default to start, got %v", b.End)
	}

	c := res.Events[2]
	if !c.AllDay {
		t.Error("VALUE=DATE must be all day")
	}
	if want := time.Date(2026, 11, 27, 0, 0, 0, 0, wib); !c.Start.Equal(want) {
		t.Errorf("all-day start = %v, want %v", c.Start, want)
	}
}

func TestParseRejectsNonCalendar(t *testing.T) {
	_, err := ical.Parse(strings.NewReader("<html><body>Please log in</body></html>"), wib)
	if !errors.Is(err, ical.ErrNotICalendar) {
		t.Fatalf("err = %v, want ErrNotICalendar", err)
	}
}

func TestParseEmptyCalendar(t *testing.T) {
	res, err := ical.Parse(strings.NewReader("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), nil)
	if err != nil || len(res.Events) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestParseQuotedParameterWithColon(t *testing.T) {
	src := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:q1\nSUMMARY;LANGUAGE=\"id:ID\":Halo\nDTSTART:20261125T100000Z\nEND:VEVENT\nEND:VCALENDAR\n"
	res, err := ical.Parse(strings.NewReader(src), wib)
	if err != nil || len(res.Events) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if res.Events[0].Summary != "Halo" {
		t.Errorf("summary = %q", res.Events[0].Summary)
	}
}
