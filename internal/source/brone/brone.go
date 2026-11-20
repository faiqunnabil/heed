// Package brone reads deadlines from Brone (the Moodle based e-learning site
// of Universitas Brawijaya) through Moodle's private calendar export URL.
//
// The export URL contains an authentication token, so it is treated as a
// secret: it is never logged and never appears in error messages.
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

	"ubot/internal/domain"
	"ubot/internal/ical"
)

const (
	maxBody        = 5 << 20 // 5 MiB is far more than any calendar export
	defaultTimeout = 30 * time.Second
	maxDescription = 400
)

// URLProvider returns the secret calendar export URL.
type URLProvider func(ctx context.Context) (string, error)

// Source implements ports.Source for Brone.
type Source struct {
	url       URLProvider
	loc       *time.Location
	client    *http.Client
	userAgent string
}

// Option customises a Source.
type Option func(*Source)

// WithHTTPClient replaces the default HTTP client (used by tests).
func WithHTTPClient(c *http.Client) Option { return func(s *Source) { s.client = c } }

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option { return func(s *Source) { s.userAgent = ua } }

// New creates a Source. loc is used for dates without an explicit time zone.
func New(urlProvider URLProvider, loc *time.Location, opts ...Option) *Source {
	if loc == nil {
		loc = time.UTC
	}
	s := &Source{url: urlProvider, loc: loc, userAgent: "ubot"}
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

// Name implements ports.Source.
func (s *Source) Name() domain.Source { return domain.SourceBrone }

// Fetch implements ports.Source.
func (s *Source) Fetch(ctx context.Context) ([]domain.Item, error) {
	raw, err := s.url(ctx)
	if err != nil {
		return nil, err
	}
	// Errors from net/url and net/http embed the full URL (and therefore the
	// token), so they are never wrapped directly.
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("brone: the calendar URL is not a valid URL")
	}
	if u.Scheme != "https" {
		return nil, errors.New("brone: the calendar URL must use https")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errors.New("brone: cannot build request")
	}
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("brone: request failed: %w", withoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("brone: unexpected HTTP status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("brone: reading response: %w", withoutURL(err))
	}
	if len(data) > maxBody {
		return nil, errors.New("brone: response is unreasonably large")
	}

	res, err := ical.Parse(bytes.NewReader(data), s.loc)
	if errors.Is(err, ical.ErrNotICalendar) {
		return nil, errors.New("brone: the URL did not return a calendar (has the export token been regenerated?)")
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
		// An all-day entry means "that day": remind relative to the end of it.
		y, m, d := ev.Start.In(s.loc).Date()
		due = time.Date(y, m, d, 23, 59, 0, 0, s.loc)
	}
	title := strings.TrimSpace(ev.Summary)
	if title == "" {
		title = "(tanpa judul)"
	}
	course := ""
	if len(ev.Categories) > 0 {
		course = ev.Categories[0]
	}
	return domain.Item{
		Source:      domain.SourceBrone,
		ExternalID:  ev.UID,
		Title:       title,
		Course:      course,
		URL:         ev.URL,
		Description: cleanDescription(ev.Description),
		DueAt:       due,
	}, true
}

func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// cleanDescription strips HTML, collapses whitespace and truncates.
func cleanDescription(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxDescription {
		s = string(r[:maxDescription-1]) + "…"
	}
	return s
}
