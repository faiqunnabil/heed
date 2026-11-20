package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/reminder"
	"heed/internal/store/memory"
)

func defaults() app.Settings {
	return app.Settings{
		Offsets:      []time.Duration{72 * time.Hour, 24 * time.Hour, 3 * time.Hour},
		Quiet:        reminder.QuietHours{Enabled: true, Start: 23 * time.Hour, End: 6 * time.Hour},
		UrgentWithin: 2 * time.Hour,
		Location:     wib,
		BriefEnabled: true,
		BriefAt:      6*time.Hour + 30*time.Minute,
		Mention:      true,
	}
}

func newSettings(store *memory.Store) *app.SettingsService {
	return app.NewSettingsService(store, defaults(), clock.NewFake(t0), quiet)
}

func TestSettingsDefaultsWithoutOverrides(t *testing.T) {
	st, err := newSettings(memory.New()).Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Overridden) != 0 || len(st.Offsets) != 3 || !st.BriefEnabled || !st.Mention {
		t.Fatalf("settings = %+v", st)
	}
}

func TestSettingsOverrideAndReset(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	svc := newSettings(store)

	for key, raw := range map[string]string{
		app.KeyOffsets:     " 1h , 2d ",
		app.KeyQuietHours:  "off",
		app.KeyBriefTime:   "7:05",
		app.KeyBriefAlways: "on",
		app.KeyMention:     "off",
	} {
		if err := svc.Set(ctx, key, raw); err != nil {
			t.Fatalf("Set(%s, %q): %v", key, raw, err)
		}
	}

	stored, _ := store.Settings(ctx)
	if stored[app.KeyOffsets] != "2d,1h" || stored[app.KeyBriefTime] != "07:05" {
		t.Errorf("values are not normalized: %v", stored)
	}

	st, err := svc.Current(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Offsets) != 2 || st.Offsets[0] != 48*time.Hour || st.Offsets[1] != time.Hour {
		t.Errorf("offsets = %v", st.Offsets)
	}
	if st.Quiet.Enabled || st.BriefAt != 7*time.Hour+5*time.Minute || !st.BriefAlways || st.Mention {
		t.Errorf("settings = %+v", st)
	}
	if len(st.Overridden) != 5 {
		t.Errorf("overridden = %v", st.Overridden)
	}
	if p, _ := svc.Policy(ctx); p.Quiet.Enabled || len(p.Offsets) != 2 || p.UrgentWithin != 2*time.Hour {
		t.Errorf("policy = %+v", p)
	}

	if err := svc.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := svc.Current(ctx); len(st.Overridden) != 0 || !st.Quiet.Enabled || len(st.Offsets) != 3 {
		t.Errorf("after reset = %+v", st)
	}
}

func TestSettingsRejectInvalidValues(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	svc := newSettings(store)

	for key, raw := range map[string]string{
		app.KeyOffsets:     "banana",
		app.KeyQuietHours:  "25:00-06:00",
		app.KeyBriefTime:   "pagi",
		app.KeyBriefAlways: "maybe",
	} {
		var invalid *app.InvalidSettingError
		if err := svc.Set(ctx, key, raw); !errors.As(err, &invalid) || invalid.Key != key {
			t.Errorf("Set(%s, %q) = %v, want InvalidSettingError", key, raw, err)
		}
	}
	if err := svc.Set(ctx, "unknown", "x"); !errors.Is(err, app.ErrUnknownSetting) {
		t.Errorf("unknown key: err = %v", err)
	}
	if stored, _ := store.Settings(ctx); len(stored) != 0 {
		t.Errorf("invalid values were stored: %v", stored)
	}
}

func TestSettingsIgnoreCorruptStoredValues(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	_ = store.PutSetting(ctx, app.KeyOffsets, "garbage", t0)
	st, err := newSettings(store).Current(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Offsets) != 3 || st.Overridden[app.KeyOffsets] {
		t.Fatalf("corrupt value must fall back to the default: %+v", st)
	}
}

func TestRemindersPickUpSettingsWithoutRestart(t *testing.T) {
	ctx := context.Background()
	e := newEnv(feedItem("a", t0.Add(30*time.Hour)))
	e.run(t)
	svc := newSettings(e.repo)
	n := &fakeNotifier{}
	rem := app.NewReminders(e.repo, e.repo, n, svc, e.clk, quiet)

	if sent, err := rem.Tick(ctx); err != nil || sent != 1 {
		t.Fatalf("tick with defaults: sent=%d err=%v", sent, err)
	}
	if err := svc.Set(ctx, app.KeyOffsets, "29h"); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	if sent, err := rem.Tick(ctx); err != nil || sent != 1 || n.calls[1].Offset != 29*time.Hour {
		t.Fatalf("tick after changing offsets: sent=%d err=%v calls=%+v", sent, err, n.calls)
	}
}
