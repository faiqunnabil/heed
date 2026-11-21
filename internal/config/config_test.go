package config_test

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"heed/internal/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validKey() string { return base64.StdEncoding.EncodeToString(make([]byte, 32)) }

func TestLoadDefaults(t *testing.T) {
	c, err := config.Load(env(map[string]string{
		config.EnvDiscordToken:     "tok",
		config.EnvDiscordChannelID: "123456789012345678",
	}), config.ModeServe)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.EncryptionKey != nil || c.KeyFile != filepath.Join("keys", "heed.key") {
		t.Errorf("key = %v, key file = %q", c.EncryptionKey, c.KeyFile)
	}
	if c.Timezone.String() != "Asia/Jakarta" {
		t.Errorf("timezone = %v", c.Timezone)
	}
	want := []time.Duration{72 * time.Hour, 24 * time.Hour, 3 * time.Hour}
	if len(c.Reminder.Offsets) != 3 {
		t.Fatalf("offsets = %v, want %v", c.Reminder.Offsets, want)
	}
	for i := range want {
		if c.Reminder.Offsets[i] != want[i] {
			t.Errorf("offset[%d] = %v, want %v", i, c.Reminder.Offsets[i], want[i])
		}
	}
	if !c.Reminder.Quiet.Enabled || c.Reminder.Quiet.Start != 23*time.Hour || c.Reminder.Quiet.End != 6*time.Hour {
		t.Errorf("quiet = %+v", c.Reminder.Quiet)
	}
	if !c.Brief.Enabled || c.Brief.At != 6*time.Hour+30*time.Minute {
		t.Errorf("brief = %+v", c.Brief)
	}
	if c.NotifyAfter != 3 {
		t.Errorf("notify after = %d", c.NotifyAfter)
	}
	if c.SyncInterval != 20*time.Minute || c.Reminder.TickInterval != time.Minute {
		t.Errorf("intervals = %v / %v", c.SyncInterval, c.Reminder.TickInterval)
	}
	if got, want := c.DBPath(), filepath.Join("data", "heed.db"); got != want {
		t.Errorf("DBPath = %q, want %q", got, want)
	}
}

func TestLoadReportsAllProblems(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		config.EnvTimezone:        "Mars/Olympus",
		config.EnvReminderOffsets: "banana",
		config.EnvSyncInterval:    "1s",
		config.EnvFailureNotify:   "0",
		config.EnvBriefTime:       "pagi",
	}), config.ModeServe)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{
		config.EnvTimezone, config.EnvReminderOffsets, config.EnvSyncInterval, config.EnvFailureNotify, config.EnvBriefTime,
		config.EnvDiscordToken, config.EnvDiscordChannelID,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s:\n%v", want, err)
		}
	}
}

func TestLoadCLIModeDoesNotRequireDiscord(t *testing.T) {
	_, err := config.Load(env(map[string]string{config.EnvEncryptionKey: validKey()}), config.ModeCLI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadRejectsBadIDsAndKey(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		config.EnvEncryptionKey:    "short",
		config.EnvDiscordChannelID: "abc",
	}), config.ModeCLI)
	if err == nil || !strings.Contains(err.Error(), config.EnvDiscordChannelID) || !strings.Contains(err.Error(), config.EnvEncryptionKey) {
		t.Fatalf("expected key and channel errors, got %v", err)
	}
}

func TestParseOffsets(t *testing.T) {
	got, err := config.ParseOffsets("3h, 1d,3d,1D,30m")
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{72 * time.Hour, 24 * time.Hour, 3 * time.Hour, 30 * time.Minute}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	for _, bad := range []string{"", "0d", "-1h", "3x", "99d", "1h30m"} {
		if _, err := config.ParseOffsets(bad); err == nil {
			t.Errorf("ParseOffsets(%q) should fail", bad)
		}
	}
}

func TestParseQuietHours(t *testing.T) {
	q, err := config.ParseQuietHours("22:30-05:15")
	if err != nil {
		t.Fatal(err)
	}
	if !q.Enabled || q.Start != 22*time.Hour+30*time.Minute || q.End != 5*time.Hour+15*time.Minute {
		t.Errorf("got %+v", q)
	}
	off, err := config.ParseQuietHours("off")
	if err != nil || off.Enabled {
		t.Errorf("off: %+v %v", off, err)
	}
	same, err := config.ParseQuietHours("08:00-08:00")
	if err != nil || same.Enabled {
		t.Errorf("same start/end must disable: %+v %v", same, err)
	}
	for _, bad := range []string{"23:00", "25:00-06:00", "a-b"} {
		if _, err := config.ParseQuietHours(bad); err == nil {
			t.Errorf("ParseQuietHours(%q) should fail", bad)
		}
	}
}

func TestParseBriefTime(t *testing.T) {
	if at, on, err := config.ParseBriefTime("06:30"); err != nil || !on || at != 6*time.Hour+30*time.Minute {
		t.Errorf("06:30 = %v %v %v", at, on, err)
	}
	if _, on, err := config.ParseBriefTime("OFF"); err != nil || on {
		t.Errorf("off = %v %v", on, err)
	}
	if _, _, err := config.ParseBriefTime("pagi"); err == nil {
		t.Error("garbage must fail")
	}
}

func TestFormatRoundTrip(t *testing.T) {
	for _, s := range []string{"3d,1d,3h", "30m", "2d,90m"} {
		offsets, err := config.ParseOffsets(s)
		if err != nil {
			t.Fatal(err)
		}
		again, err := config.ParseOffsets(config.FormatOffsets(offsets))
		if err != nil || len(again) != len(offsets) {
			t.Fatalf("round trip of %q: %v %v", s, again, err)
		}
		for i := range offsets {
			if again[i] != offsets[i] {
				t.Errorf("round trip of %q: %v != %v", s, again, offsets)
			}
		}
	}
	for _, s := range []string{"23:00-06:00", "off", "12:30-13:15"} {
		q, err := config.ParseQuietHours(s)
		if err != nil || config.FormatQuietHours(q) != s {
			t.Errorf("quiet %q -> %q (%v)", s, config.FormatQuietHours(q), err)
		}
	}
}
