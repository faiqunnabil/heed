package app_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/store/memory"
)

func TestBindingFromStore(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	svc := app.NewBindingService(store, app.Binding{}, clock.NewFake(t0))

	if b, err := svc.Load(ctx); err != nil || b.Bound() || svc.Fixed() {
		t.Fatalf("fresh binding = %+v, %v", b, err)
	}
	want := app.Binding{ChannelID: "100", OwnerID: "200"}
	if err := svc.Bind(ctx, want); err != nil {
		t.Fatal(err)
	}
	if svc.Current() != want {
		t.Errorf("current = %+v", svc.Current())
	}

	reloaded := app.NewBindingService(store, app.Binding{}, clock.NewFake(t0))
	if b, err := reloaded.Load(ctx); err != nil || b != want {
		t.Fatalf("binding must survive a restart: %+v, %v", b, err)
	}
	if err := svc.Bind(ctx, app.Binding{ChannelID: "100"}); err == nil {
		t.Error("a binding without an owner must be rejected")
	}
}

func TestBindingFixedByEnvironment(t *testing.T) {
	ctx := context.Background()
	fixed := app.Binding{ChannelID: "1", OwnerID: "2"}
	svc := app.NewBindingService(memory.New(), fixed, clock.NewFake(t0))
	if b, err := svc.Load(ctx); err != nil || b != fixed || !svc.Fixed() || svc.Current() != fixed {
		t.Fatalf("fixed binding = %+v, %v", b, err)
	}
	if err := svc.Bind(ctx, app.Binding{ChannelID: "3", OwnerID: "4"}); !errors.Is(err, app.ErrBindingFixed) {
		t.Errorf("Bind err = %v, want ErrBindingFixed", err)
	}
}

func TestSetupCode(t *testing.T) {
	code, err := app.NewSetupCode()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$`).MatchString(code) {
		t.Errorf("code %q has an unexpected format", code)
	}
	other, _ := app.NewSetupCode()
	if other == code {
		t.Error("two codes in a row must differ")
	}
	for _, got := range []string{code, " " + code + " ", code[:4] + code[5:]} {
		if !app.SetupCodeMatches(code, got) {
			t.Errorf("SetupCodeMatches(%q, %q) = false", code, got)
		}
	}
	if app.SetupCodeMatches(code, "ABCD-EFGH") || app.SetupCodeMatches("", "") {
		t.Error("wrong or empty codes must not match")
	}
}

type fakeSecrets map[string]string

func (f fakeSecrets) Set(_ context.Context, name, value string) error {
	f[name] = value
	return nil
}

func TestConnector(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	secrets := fakeSecrets{}
	var tested string
	testErr := error(nil)
	c := app.NewConnector("brone_ical_url", func(_ context.Context, u string) error { tested = u; return testErr }, secrets, e.sync)

	for _, bad := range []string{"", "not a url", "http://brone.test/export", "https://"} {
		if _, err := c.Connect(ctx, bad); !errors.Is(err, app.ErrInvalidFeedURL) {
			t.Errorf("Connect(%q) = %v, want ErrInvalidFeedURL", bad, err)
		}
	}

	testErr = errors.New("not a calendar")
	if _, err := c.Connect(ctx, "https://brone.test/export?token=x"); err == nil || len(secrets) != 0 {
		t.Fatalf("a failing feed must not be saved: err=%v secrets=%v", err, secrets)
	}

	testErr = nil
	rep, err := c.Connect(ctx, "  https://brone.test/export?token=x  ")
	if err != nil {
		t.Fatal(err)
	}
	if tested != "https://brone.test/export?token=x" || secrets["brone_ical_url"] != tested || rep.Added != 1 {
		t.Errorf("tested=%q secrets=%v report=%+v", tested, secrets, rep)
	}
}

type fakeAuth struct {
	logins   int
	verified string
	loginErr error
}

func (f *fakeAuth) Login(_ context.Context, user, pass string) (string, error) {
	f.logins++
	if f.loginErr != nil {
		return "", f.loginErr
	}
	return "token-for-" + user, nil
}

func (f *fakeAuth) NormalizeKey(input string) string { return strings.TrimSpace(input) }

func (f *fakeAuth) LaunchURL() string { return "https://brone.test/launch" }

func (f *fakeAuth) Verify(_ context.Context, token string) (string, error) {
	f.verified = token
	return "Abil", nil
}

func TestSubmissionLinker(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(48*time.Hour)))
	secrets := fakeSecrets{}
	auth := &fakeAuth{}
	l := app.NewSubmissionLinker("brone_ws_token", auth, secrets, e.sync)

	if _, err := l.Link(ctx, "nim", "", ""); !errors.Is(err, app.ErrMissingLogin) {
		t.Errorf("missing password: err = %v", err)
	}
	if _, err := l.Link(ctx, " nim ", "pw", ""); err != nil {
		t.Fatal(err)
	}
	if secrets["brone_ws_token"] != "token-for-nim" || auth.verified != "token-for-nim" {
		t.Errorf("secrets = %v, verified = %q", secrets, auth.verified)
	}
	for _, v := range secrets {
		if v == "pw" {
			t.Fatal("the password must never be stored")
		}
	}

	if _, err := l.Link(ctx, "", "", "  pasted-key  "); err != nil || secrets["brone_ws_token"] != "pasted-key" || auth.logins != 1 {
		t.Errorf("pasted key: err=%v secrets=%v logins=%d", err, secrets, auth.logins)
	}

	auth.loginErr = errors.New("invalid login")
	delete(secrets, "brone_ws_token")
	if _, err := l.Link(ctx, "nim", "wrong", ""); err == nil || len(secrets) != 0 {
		t.Errorf("a failed login must not store anything: err=%v secrets=%v", err, secrets)
	}
}
