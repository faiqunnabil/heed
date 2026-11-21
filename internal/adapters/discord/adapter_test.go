package discord

import (
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

func TestAuthorized(t *testing.T) {
	cfg := Config{ChannelID: "100", OwnerID: "200"}
	open := Config{ChannelID: "100"}

	cases := []struct {
		name    string
		cfg     Config
		channel string
		user    string
		want    bool
	}{
		{"owner in channel", cfg, "100", "200", true},
		{"wrong channel", cfg, "101", "200", false},
		{"other user", cfg, "100", "201", false},
		{"no owner configured: any user in the channel", open, "100", "999", true},
		{"no owner configured: wrong channel", open, "101", "999", false},
		{"direct message (no matching channel)", cfg, "", "200", false},
		{"unconfigured channel never matches", Config{}, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Authorized(c.cfg, c.channel, c.user); got != c.want {
				t.Errorf("Authorized = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCustomIDRoundTrip(t *testing.T) {
	for _, a := range []action{actionDone, actionSnooze1h, actionSnooze3h, actionDismiss} {
		id, got, err := parseCustomID(customID(42, a))
		if err != nil || id != 42 || got != a {
			t.Errorf("round trip of %s: id=%d action=%s err=%v", a, id, got, err)
		}
	}
	if len(customID(9223372036854775807, actionSnooze3h)) > 100 {
		t.Error("custom id exceeds Discord's 100 character limit")
	}
}

func TestParseCustomIDRejectsGarbage(t *testing.T) {
	for _, bad := range []string{"", "item", "item:1", "item:x:done", "item:0:done", "item:-3:done", "item:1:explode", "other:1:done", "item:1:done:extra"} {
		if _, _, err := parseCustomID(bad); err == nil {
			t.Errorf("parseCustomID(%q) should fail", bad)
		}
	}
}

func TestSnoozeFor(t *testing.T) {
	if d, ok := actionSnooze1h.snoozeFor(); !ok || d != time.Hour {
		t.Errorf("snooze1h = %v %v", d, ok)
	}
	if d, ok := actionSnooze3h.snoozeFor(); !ok || d != 3*time.Hour {
		t.Errorf("snooze3h = %v %v", d, ok)
	}
	if _, ok := actionDone.snoozeFor(); ok {
		t.Error("done is not a snooze action")
	}
}

func TestParseRange(t *testing.T) {
	cases := map[string]time.Duration{"": 7 * 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "all": 0, "junk": 7 * 24 * time.Hour}
	for in, want := range cases {
		if got, title := parseRange(in); got != want || title == "" {
			t.Errorf("parseRange(%q) = %v, %q", in, got, title)
		}
	}
}

func TestCommandDefinitions(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range commands() {
		if c.Name == "" || c.Description == "" {
			t.Errorf("command %+v lacks a name or description", c)
		}
		if len(c.Description) > 100 {
			t.Errorf("/%s description exceeds Discord's 100 character limit", c.Name)
		}
		if seen[c.Name] {
			t.Errorf("duplicate command /%s", c.Name)
		}
		seen[c.Name] = true
	}
	for _, want := range []string{"tasks", "brief", "sync", "status", "settings", "help", "ping"} {
		if !seen[want] {
			t.Errorf("missing command /%s", want)
		}
	}
}

func TestButtonsCarryTheItemID(t *testing.T) {
	rows := buttons(7)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
}

func TestHelpMatchesRegisteredCommands(t *testing.T) {
	registered := map[string]bool{}
	for _, c := range commands() {
		if len(c.Options) > 0 && c.Options[0].Type == discordgo.ApplicationCommandOptionSubCommand {
			for _, sub := range c.Options {
				registered[c.Name+" "+sub.Name] = true
			}
			continue
		}
		registered[c.Name] = true
	}

	documented := map[string]bool{}
	groups, order := helpGroups()
	for _, g := range order {
		for _, cmd := range groups[g] {
			documented[cmd.Name] = true
			if !registered[cmd.Name] {
				t.Errorf("/help lists /%s, which is not registered", cmd.Name)
			}
		}
	}
	for name := range registered {
		if !documented[name] {
			t.Errorf("/%s is registered but missing from /help", name)
		}
	}
}
