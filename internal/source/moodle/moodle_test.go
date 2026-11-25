package moodle_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"heed/internal/ports"
	"heed/internal/source/moodle"
)

const token = "tok-123"

type fakeMoodle struct {
	calls []string
}

func (f *fakeMoodle) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }

		if r.URL.Path == "/login/token.php" {
			if r.Form.Get("service") != "moodle_mobile_app" {
				t.Errorf("service = %q", r.Form.Get("service"))
			}
			if r.Form.Get("username") == "245150201111031" && r.Form.Get("password") == "right" {
				reply(map[string]string{"token": token})
				return
			}
			reply(map[string]string{"error": "Invalid login, please try again", "errorcode": "invalidlogin"})
			return
		}

		if r.Form.Get("wstoken") != token {
			reply(map[string]string{"exception": "moodle_exception", "errorcode": "invalidtoken", "message": "Invalid token"})
			return
		}
		fn := r.Form.Get("wsfunction")
		f.calls = append(f.calls, fn)
		switch fn {
		case "core_webservice_get_site_info":
			reply(map[string]any{"fullname": "Abil", "userid": 7})
		case "core_enrol_get_users_courses":
			if r.Form.Get("userid") != "7" {
				t.Errorf("userid = %q", r.Form.Get("userid"))
			}
			reply([]map[string]any{
				{"shortname": "CIF61233_2024|174.04.17|2026.1", "fullname": "Administrasi Sistem   Server &amp; Jaringan"},
				{"shortname": "COM60051", "fullname": "Metodologi Penelitian"},
				{"shortname": "", "fullname": "Ignored"},
			})
		case "core_calendar_get_action_events_by_timesort":
			reply(map[string]any{"events": []map[string]any{{"id": 101}}})
		case "core_calendar_get_calendar_event_by_id":
			modules := map[string][2]any{"102": {"assign", 501}, "103": {"quiz", 2}, "104": {"assign", 3}, "106": {"forum", 4}}
			m, ok := modules[r.Form.Get("eventid")]
			if !ok {
				reply(map[string]string{"exception": "moodle_exception", "errorcode": "invalidrecord"})
				return
			}
			reply(map[string]any{"event": map[string]any{"modulename": m[0], "instance": m[1]}})
		case "core_course_get_course_module":
			if r.Form.Get("cmid") != "501" {
				reply(map[string]string{"exception": "moodle_exception", "errorcode": "invalidrecord"})
				return
			}
			reply(map[string]any{"cm": map[string]any{"instance": 1, "modname": "assign"}})
		case "mod_assign_get_submission_status":
			status, ok := map[string]string{"1": "submitted", "3": "new"}[r.Form.Get("assignid")]
			if !ok {
				reply(map[string]string{"exception": "moodle_exception", "errorcode": "invalidrecord"})
				return
			}
			reply(map[string]any{"lastattempt": map[string]any{"submission": map[string]string{"status": status}}})
		case "mod_quiz_get_user_attempts":
			reply(map[string]any{"attempts": []map[string]any{{"id": 9}}})
		default:
			t.Errorf("unexpected function %s", fn)
		}
	})
}

func newClient(t *testing.T, tok string) (*moodle.Client, *fakeMoodle) {
	t.Helper()
	f := &fakeMoodle{}
	srv := httptest.NewTLSServer(f.handler(t))
	t.Cleanup(srv.Close)
	c := moodle.New(srv.URL, func(context.Context) (string, error) { return tok, nil },
		moodle.WithHTTPClient(srv.Client()), moodle.WithClock(func() time.Time { return time.Unix(1_795_000_000, 0) }))
	return c, f
}

func TestLogin(t *testing.T) {
	c, _ := newClient(t, "")
	got, err := c.Login(context.Background(), "245150201111031", "right")
	if err != nil || got != token {
		t.Fatalf("login = %q, %v", got, err)
	}
	_, err = c.Login(context.Background(), "245150201111031", "s3cret-wrong")
	if !errors.Is(err, ports.ErrSourceAuth) {
		t.Fatalf("bad login err = %v, want ErrSourceAuth", err)
	}
	if strings.Contains(err.Error(), "s3cret-wrong") {
		t.Fatalf("error leaks the password: %v", err)
	}
}

func TestVerify(t *testing.T) {
	c, _ := newClient(t, "")
	if name, err := c.Verify(context.Background(), token); err != nil || name != "Abil" {
		t.Fatalf("verify = %q, %v", name, err)
	}
	if _, err := c.Verify(context.Background(), "nope"); !errors.Is(err, ports.ErrSourceAuth) {
		t.Fatalf("invalid token err = %v, want ErrSourceAuth", err)
	}
}

func TestSubmitted(t *testing.T) {
	c, f := newClient(t, token)
	host := "127.0.0.1"
	ids := []string{
		"101@" + host,
		"102@" + host,
		"103@" + host,
		"104@" + host,
		"105@" + host,
		"106@" + host,
		"107@other.example",
		"garbage",
	}
	got, err := c.Submitted(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"102@" + host: true, "103@" + host: true}
	if len(got) != len(want) {
		t.Fatalf("submitted = %v, want %v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Errorf("%s should be submitted (got %v)", k, got)
		}
	}
	if n := strings.Count(strings.Join(f.calls, " "), "core_calendar_get_calendar_event_by_id"); n != 5 {
		t.Errorf("event lookups = %d, want 5 (pending and foreign events are skipped)", n)
	}
}

func TestSubmittedRejectsRevokedKey(t *testing.T) {
	c, _ := newClient(t, "revoked")
	_, err := c.Submitted(context.Background(), []string{"102@127.0.0.1"})
	if !errors.Is(err, ports.ErrSourceAuth) {
		t.Fatalf("err = %v, want ErrSourceAuth", err)
	}
}

func TestNormalizeKey(t *testing.T) {
	c := moodle.New("https://brone.example", nil)
	encoded := base64.StdEncoding.EncodeToString([]byte("0123abcd:::0f1e2d3c4b5a69788796a5b4c3d2e1f0:::privatetok"))
	const key = "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
	cases := [][2]string{
		{key, key},
		{"  " + key + " ", key},
		{"moodlemobile://token=" + encoded, key},
		{"moodlemobile://token=" + strings.TrimRight(encoded, "="), key},
		{`<a href="moodlemobile://token=` + encoded + `" id="launchapp">Click here to launch the app</a>`, key},
		{"moodlemobile://token=not-base64!", "moodlemobile://token=not-base64!"},
	}
	for _, c2 := range cases {
		if got := c.NormalizeKey(c2[0]); got != c2[1] {
			t.Errorf("NormalizeKey(%q) = %q, want %q", c2[0], got, c2[1])
		}
	}
	if got := c.LaunchURL(); got != "view-source:https://brone.example/admin/tool/mobile/launch.php?service=moodle_mobile_app&passport=heed&urlscheme=moodlemobile&confirmed=1" {
		t.Errorf("LaunchURL = %q", got)
	}
}

func TestCourseNames(t *testing.T) {
	c, f := newClient(t, token)
	names, err := c.CourseNames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"CIF61233": "Administrasi Sistem Server & Jaringan", "COM60051": "Metodologi Penelitian"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for k, v := range want {
		if names[k] != v {
			t.Errorf("%s = %q, want %q", k, names[k], v)
		}
	}

	calls := len(f.calls)
	if _, err := c.CourseNames(context.Background()); err != nil || len(f.calls) != calls {
		t.Errorf("course names must be cached: err=%v calls %d -> %d", err, calls, len(f.calls))
	}
}

func TestCourseNamesRejectsRevokedKey(t *testing.T) {
	c, _ := newClient(t, "revoked")
	if _, err := c.CourseNames(context.Background()); !errors.Is(err, ports.ErrSourceAuth) {
		t.Fatalf("err = %v, want ErrSourceAuth", err)
	}
}
