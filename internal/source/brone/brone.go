package brone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"heed/internal/domain"
	"heed/internal/ical"
	"heed/internal/ports"
)

const (
	maxBody        = 5 << 20
	defaultTimeout = 30 * time.Second
	maxDescription = 400
)

type URLProvider func(ctx context.Context) (string, error)

type Source struct {
	url       URLProvider
	loc       *time.Location
	client    *http.Client
	userAgent string
}

type Option func(*Source)

func WithHTTPClient(c *http.Client) Option { return func(s *Source) { s.client = c } }

func WithUserAgent(ua string) Option { return func(s *Source) { s.userAgent = ua } }

func New(urlProvider URLProvider, loc *time.Location, opts ...Option) *Source {
	if loc == nil {
		loc = time.UTC
	}
	s := &Source{url: urlProvider, loc: loc, userAgent: "heed"}
	for _, o := range opts {
		o(s)
	}
	if s.client == nil {
		s.client = &http.Client{
			Timeout: defaultTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "https" {
					return errors.New("redirect to a non-https URL refused")
				}
				return nil
			},
		}
	}
	return s
}

func (s *Source) Name() domain.Source { return domain.SourceBrone }

func (s *Source) Fetch(ctx context.Context) ([]domain.Item, error) {
	raw, err := s.url(ctx)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, sourceErr(ports.ErrSourceNotConfigured, "brone: the calendar URL is not a valid URL", nil)
	}
	if u.Scheme != "https" {
		return nil, sourceErr(ports.ErrSourceNotConfigured, "brone: the calendar URL must use https", nil)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, http.NoBody)
	if err != nil {
		return nil, errors.New("brone: cannot build request")
	}
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")

	resp, err := s.client.Do(req)
	if err != nil {
		// net/http errors embed the tokenized URL, so it must be stripped before wrapping.
		return nil, sourceErr(ports.ErrSourceUnavailable, "brone: request failed", withoutURL(err))
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return nil, sourceErr(ports.ErrSourceAuth, fmt.Sprintf("brone: HTTP status %d", resp.StatusCode), nil)
	default:
		return nil, sourceErr(ports.ErrSourceUnavailable, fmt.Sprintf("brone: HTTP status %d", resp.StatusCode), nil)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, sourceErr(ports.ErrSourceUnavailable, "brone: reading response", withoutURL(err))
	}
	if len(data) > maxBody {
		return nil, errors.New("brone: response is unreasonably large")
	}

	res, err := ical.Parse(bytes.NewReader(data), s.loc)
	if errors.Is(err, ical.ErrNotICalendar) {
		return nil, sourceErr(ports.ErrSourceAuth, "brone: the URL did not return a calendar (has the export token been regenerated?)", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("brone: parsing calendar: %w", err)
	}

	items := make([]domain.Item, 0, len(res.Events))
	for _, ev := range res.Events {
		if it, ok := s.toItem(ev); ok {
			items = append(items, it)
		}
	}
	return items, nil
}

func (s *Source) toItem(ev ical.Event) (domain.Item, bool) {
	if ev.Status == "CANCELLED" {
		return domain.Item{}, false
	}
	due := ev.Start
	if ev.AllDay {
		y, m, d := ev.Start.In(s.loc).Date()
		due = time.Date(y, m, d, 23, 59, 0, 0, s.loc)
	}
	title := cleanTitle(ev.Summary)
	if title == "" {
		title = "(untitled)"
	}
	return domain.Item{
		Source:      domain.SourceBrone,
		ExternalID:  ev.UID,
		Title:       title,
		Course:      courseCode(ev.Categories),
		URL:         eventURL(ev),
		Description: cleanDescription(ev.Description),
		DueAt:       due,
	}, true
}

func sourceErr(kind error, msg string, err error) error {
	return &ports.SourceError{Kind: kind, Msg: msg, Err: err}
}

func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var dueSuffixes = []string{" is due", " closes", " should be completed"}

func cleanTitle(s string) string {
	s = strings.TrimSpace(s)
	for _, suffix := range dueSuffixes {
		if t, ok := strings.CutSuffix(s, suffix); ok && strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t)
		}
	}
	return s
}

var yearSuffix = regexp.MustCompile(`_\d{4}$`)

func courseCode(categories []string) string {
	if len(categories) == 0 {
		return ""
	}
	code, _, _ := strings.Cut(categories[0], "|")
	return yearSuffix.ReplaceAllString(strings.TrimSpace(code), "")
}

var moodleUID = regexp.MustCompile(`^(\d+)@([a-z0-9.-]+\.[a-z]{2,})$`)

func eventURL(ev ical.Event) string {
	if ev.URL != "" {
		return ev.URL
	}
	m := moodleUID.FindStringSubmatch(strings.ToLower(ev.UID))
	if m == nil {
		return ""
	}
	return fmt.Sprintf("https://%s/calendar/view.php?view=day&time=%d", m[2], ev.Start.Unix())
}

var (
	tagRe         = regexp.MustCompile(`<[^>]*>`)
	breakTagRe    = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</div>|</li>`)
	listItemTagRe = regexp.MustCompile(`(?i)<li[^>]*>`)
	footnoteRef   = regexp.MustCompile(`\s*\[\d+\]`)
)

const linksFooter = "\nLinks:\n------"

func cleanDescription(s string) string {
	if before, _, found := strings.Cut(s, linksFooter); found {
		s = footnoteRef.ReplaceAllString(before, "")
	}
	s = breakTagRe.ReplaceAllString(s, "\n")
	s = listItemTagRe.ReplaceAllString(s, "\n• ")
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)

	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if rest, ok := strings.CutPrefix(line, "* "); ok {
			line = "• " + rest
		}
		if line != "" && line != "•" {
			lines = append(lines, line)
		}
	}
	s = strings.Join(lines, "\n")
	if r := []rune(s); len(r) > maxDescription {
		s = string(r[:maxDescription-1]) + "…"
	}
	return s
}
