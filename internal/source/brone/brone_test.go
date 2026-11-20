package brone_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/source/brone"
)

var wib = time.FixedZone("WIB", 7*3600)

const feed = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//synthetic//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:1001@lms.example.test\r\nSUMMARY:Tugas 1 is due\r\n" +
	"DESCRIPTION:<p>Kumpulkan &amp; unggah <b>PDF</b></p>\\n<p>Maks 10 MB</p>\r\n" +
	"DTSTART:20261125T165900Z\r\nDTEND:20261125T165900Z\r\nCATEGORIES:Basis Data\r\nURL:https://lms.example.test/mod/assign/view.php?id=7\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:1002@lms.example.test\r\nSUMMARY:Libur\r\nDTSTART;VALUE=DATE:20261127\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:1003@lms.example.test\r\nSUMMARY:Dibatalkan\r\nSTATUS:CANCELLED\r\nDTSTART:20261128T010000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:1004@lms.example.test\r\nDTSTART:20261129T010000Z\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func provider(u string) brone.URLProvider {
	return func(context.Context) (string, error) { return u, nil }
}

func TestFetch(t *testing.T) {
	var gotUA, gotQuery string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotQuery = r.UserAgent(), r.URL.RawQuery
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	s := brone.New(provider(srv.URL+"/export?token=SECRET"), wib,
		brone.WithHTTPClient(srv.Client()), brone.WithUserAgent("heed/test"))
	items, err := s.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "heed/test" || gotQuery != "token=SECRET" {
		t.Errorf("request: UA=%q query=%q", gotUA, gotQuery)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3 (canceled event dropped): %+v", len(items), items)
	}

	a := items[0]
	if a.Source != domain.SourceBrone || a.ExternalID != "1001@lms.example.test" {
		t.Errorf("identity = %+v", a)
	}
	if a.Title != "Tugas 1" || a.Course != "Basis Data" {
		t.Errorf("title/course = %q / %q", a.Title, a.Course)
	}
	if a.Description != "Kumpulkan & unggah PDF Maks 10 MB" {
		t.Errorf("description = %q", a.Description)
	}
	if a.URL != "https://lms.example.test/mod/assign/view.php?id=7" {
		t.Errorf("url = %q", a.URL)
	}
	if want := time.Date(2026, 11, 25, 16, 59, 0, 0, time.UTC); !a.DueAt.Equal(want) {
		t.Errorf("due = %v, want %v", a.DueAt, want)
	}

	allDay := items[1]
	if want := time.Date(2026, 11, 27, 23, 59, 0, 0, wib); !allDay.DueAt.Equal(want) {
		t.Errorf("all-day due = %v, want %v", allDay.DueAt, want)
	}
	if items[2].Title != "(tanpa judul)" {
		t.Errorf("untitled event title = %q", items[2].Title)
	}
}

func TestFetchNeverLeaksTheToken(t *testing.T) {
	const token = "token=SECRET"

	t.Run("http status", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		_, err := brone.New(provider(srv.URL+"/x?"+token), wib, brone.WithHTTPClient(srv.Client())).Fetch(context.Background())
		assertErrWithoutToken(t, err, token)
	})

	t.Run("connection failure", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		u, client := srv.URL+"/x?"+token, srv.Client()
		srv.Close()
		_, err := brone.New(provider(u), wib, brone.WithHTTPClient(client)).Fetch(context.Background())
		assertErrWithoutToken(t, err, token)
	})

	t.Run("invalid url", func(t *testing.T) {
		_, err := brone.New(provider("https://exa mple.test/?"+token), wib).Fetch(context.Background())
		assertErrWithoutToken(t, err, token)
	})

	t.Run("plain http is refused", func(t *testing.T) {
		_, err := brone.New(provider("http://example.test/?"+token), wib).Fetch(context.Background())
		assertErrWithoutToken(t, err, token)
	})
}

func assertErrWithoutToken(t *testing.T, err error, token string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error leaks the secret: %v", err)
	}
}

func TestFetchRejectsLoginPage(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><form>Login</form></html>"))
	}))
	defer srv.Close()
	_, err := brone.New(provider(srv.URL+"/x?token=SECRET"), wib, brone.WithHTTPClient(srv.Client())).Fetch(context.Background())
	if err == nil || !strings.Contains(err.Error(), "did not return a calendar") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchRejectsHugeBody(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("x", 1<<20))
		for i := 0; i < 6; i++ {
			_, _ = w.Write(chunk)
		}
	}))
	defer srv.Close()
	_, err := brone.New(provider(srv.URL+"/x"), wib, brone.WithHTTPClient(srv.Client())).Fetch(context.Background())
	if err == nil || !strings.Contains(err.Error(), "large") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchPropagatesProviderError(t *testing.T) {
	want := errors.New("not configured")
	_, err := brone.New(func(context.Context) (string, error) { return "", want }, wib).Fetch(context.Background())
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestFetchMoodleExport(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "moodle-export.ics"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	items, err := brone.New(provider(srv.URL), wib, brone.WithHTTPClient(srv.Client())).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Item{
		{
			ExternalID:  "500101@brone.ub.ac.id",
			Title:       "Laporan Praktikum 3",
			Course:      "CIF61001",
			URL:         "https://brone.ub.ac.id/calendar/view.php?view=day&time=1795625940",
			Description: "kerjakan sesuai panduan https://example.com/panduan",
			DueAt:       time.Date(2026, 11, 25, 23, 59, 0, 0, wib),
		},
		{
			ExternalID: "500102@brone.ub.ac.id",
			Title:      "Proposal Proyek",
			Course:     "COM60002",
			URL:        "https://brone.ub.ac.id/calendar/view.php?view=day&time=1795798800",
			DueAt:      time.Date(2026, 11, 28, 0, 0, 0, 0, wib),
		},
		{
			ExternalID:  "500103@brone.ub.ac.id",
			Title:       "LK 02 - Administrasi Server",
			Course:      "CIF61233",
			URL:         "https://brone.ub.ac.id/calendar/view.php?view=day&time=1795842720",
			Description: "Pengguna dan izin, sistem berkas, proses dan layanan",
			DueAt:       time.Date(2026, 11, 28, 12, 12, 0, 0, wib),
		},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %d, want %d", len(items), len(want))
	}
	for i, w := range want {
		got := items[i]
		if got.ExternalID != w.ExternalID || got.Title != w.Title || got.Course != w.Course ||
			got.URL != w.URL || got.Description != w.Description || !got.DueAt.Equal(w.DueAt) {
			t.Errorf("item %d:\n got  %+v\n want %+v", i, got, w)
		}
	}
}

func TestFetchClassifiesFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		url    func(srv string) string
		want   error
	}{
		{"login page", http.StatusOK, "<html><form>Login</form></html>", nil, ports.ErrSourceAuth},
		{"forbidden", http.StatusForbidden, "", nil, ports.ErrSourceAuth},
		{"not found", http.StatusNotFound, "", nil, ports.ErrSourceAuth},
		{"server error", http.StatusInternalServerError, "", nil, ports.ErrSourceUnavailable},
		{"rate limited", http.StatusTooManyRequests, "", nil, ports.ErrSourceUnavailable},
		{"plain http", http.StatusOK, feed, func(srv string) string { return strings.Replace(srv, "https://", "http://", 1) }, ports.ErrSourceNotConfigured},
		{"not a url", http.StatusOK, feed, func(string) string { return "::" }, ports.ErrSourceNotConfigured},
		{"unreachable", http.StatusOK, feed, func(string) string { return "https://127.0.0.1:1/export?token=SECRET" }, ports.ErrSourceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			u := srv.URL + "/export?token=SECRET"
			if c.url != nil {
				u = c.url(srv.URL)
			}
			_, err := brone.New(provider(u), wib, brone.WithHTTPClient(srv.Client())).Fetch(context.Background())
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want kind %v", err, c.want)
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("error leaks the token: %v", err)
			}
		})
	}
}
