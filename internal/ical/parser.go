// Package ical is a small, dependency free reader for the subset of RFC 5545
// (iCalendar) that Moodle's calendar export uses.
//
// It understands line unfolding, parameters, text escaping, UTC / TZID /
// floating / all-day date values and ignores nested components such as
// VTIMEZONE and VALARM. Recurrence rules are not expanded.
package ical

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"time"
)

// ErrNotICalendar is returned when the input has no VCALENDAR component,
// for example when a login page was served instead of the calendar.
var ErrNotICalendar = errors.New("response is not an iCalendar document")

// Event is a VEVENT.
type Event struct {
	UID         string
	Summary     string
	Description string
	Location    string
	URL         string
	Status      string
	Categories  []string
	Start       time.Time
	End         time.Time
	AllDay      bool
}

// Result is the outcome of Parse.
type Result struct {
	Events  []Event
	Skipped int // VEVENTs without UID or with an unusable start date
}

type property struct {
	name   string
	params map[string]string
	value  string
}

// Parse reads an iCalendar stream. Dates without a time zone are interpreted
// in fallback.
func Parse(r io.Reader, fallback *time.Location) (Result, error) {
	if fallback == nil {
		fallback = time.UTC
	}
	lines, err := readUnfolded(r)
	if err != nil {
		return Result{}, err
	}

	var (
		res    Result
		stack  []string
		cur    *Event
		curBad bool
		sawCal bool
	)
	top := func() string {
		if len(stack) == 0 {
			return ""
		}
		return stack[len(stack)-1]
	}

	for _, ln := range lines {
		p, ok := parseLine(ln)
		if !ok {
			continue
		}
		switch p.name {
		case "BEGIN":
			comp := strings.ToUpper(strings.TrimSpace(p.value))
			stack = append(stack, comp)
			switch comp {
			case "VCALENDAR":
				sawCal = true
			case "VEVENT":
				if cur == nil {
					cur, curBad = &Event{}, false
				}
			}
			continue
		case "END":
			comp := strings.ToUpper(strings.TrimSpace(p.value))
			if comp == "VEVENT" && top() == "VEVENT" && cur != nil {
				if curBad || cur.UID == "" || cur.Start.IsZero() {
					res.Skipped++
				} else {
					if cur.End.IsZero() {
						cur.End = cur.Start
					}
					res.Events = append(res.Events, *cur)
				}
				cur = nil
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		// Only properties that belong directly to a VEVENT are interesting.
		if cur == nil || top() != "VEVENT" {
			continue
		}
		switch p.name {
		case "UID":
			cur.UID = strings.TrimSpace(p.value)
		case "SUMMARY":
			cur.Summary = unescape(p.value)
		case "DESCRIPTION":
			cur.Description = unescape(p.value)
		case "LOCATION":
			cur.Location = unescape(p.value)
		case "URL":
			cur.URL = strings.TrimSpace(p.value)
		case "STATUS":
			cur.Status = strings.ToUpper(strings.TrimSpace(p.value))
		case "CATEGORIES":
			for _, c := range splitOutsideQuotes(p.value, ',') {
				if c = strings.TrimSpace(unescape(c)); c != "" {
					cur.Categories = append(cur.Categories, c)
				}
			}
		case "DTSTART":
			t, allDay, err := parseDateTime(p, fallback)
			if err != nil {
				curBad = true
				break
			}
			cur.Start, cur.AllDay = t, allDay
		case "DTEND":
			if t, _, err := parseDateTime(p, fallback); err == nil {
				cur.End = t
			}
		}
	}

	if !sawCal {
		return Result{}, ErrNotICalendar
	}
	return res, nil
}

func readUnfolded(r io.Reader) ([]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var lines []string
	for sc.Scan() {
		line := sc.Text() // ScanLines already strips a trailing \r
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		lines = append(lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func parseLine(line string) (property, bool) {
	colon := -1
	inQuote := false
scan:
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case ':':
			if !inQuote {
				colon = i
				break scan
			}
		}
	}
	if colon <= 0 {
		return property{}, false
	}
	head, value := line[:colon], line[colon+1:]
	parts := splitOutsideQuotes(head, ';')
	p := property{name: strings.ToUpper(strings.TrimSpace(parts[0])), value: value}
	for _, kv := range parts[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if p.params == nil {
			p.params = map[string]string{}
		}
		p.params[strings.ToUpper(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
	}
	return p, p.name != ""
}

func splitOutsideQuotes(s string, sep byte) []string {
	var out []string
	inQuote := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuote = !inQuote
		case sep:
			if !inQuote {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default: // \\ \, \; and anything else: the escaped character itself
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func parseDateTime(p property, fallback *time.Location) (t time.Time, allDay bool, err error) {
	v := strings.TrimSpace(p.value)
	if strings.EqualFold(p.params["VALUE"], "DATE") || len(v) == 8 {
		t, err = time.ParseInLocation("20060102", v, fallback)
		return t, true, err
	}
	if strings.HasSuffix(v, "Z") {
		t, err = time.Parse("20060102T150405Z", v)
		return t, false, err
	}
	loc := fallback
	if tz := p.params["TZID"]; tz != "" {
		if l, lerr := time.LoadLocation(tz); lerr == nil {
			loc = l
		}
	}
	t, err = time.ParseInLocation("20060102T150405", v, loc)
	return t, false, err
}
