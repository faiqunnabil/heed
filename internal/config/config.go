// Package config loads and validates runtime configuration.
//
// Configuration comes from environment variables only (twelve-factor style).
// Credentials that belong to the user (Brone calendar URL, later SIAM and
// Google tokens) are NOT configuration: they live encrypted in the database
// and are managed with `ubot secret`.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ubot/internal/reminder"
)

// Mode selects which settings are mandatory.
type Mode int

const (
	// ModeServe runs the long-lived bot. Discord settings are required.
	ModeServe Mode = iota
	// ModeCLI runs one-shot commands such as `ubot secret` or `ubot sync`.
	ModeCLI
)

// Environment variable names.
const (
	EnvDiscordToken     = "UBOT_DISCORD_TOKEN"
	EnvDiscordGuildID   = "UBOT_DISCORD_GUILD_ID"
	EnvDiscordChannelID = "UBOT_DISCORD_CHANNEL_ID"
	EnvDiscordOwnerID   = "UBOT_DISCORD_OWNER_ID"
	EnvEncryptionKey    = "UBOT_ENCRYPTION_KEY"
	EnvDataDir          = "UBOT_DATA_DIR"
	EnvTimezone         = "UBOT_TIMEZONE"
	EnvReminderOffsets  = "UBOT_REMINDER_OFFSETS"
	EnvQuietHours       = "UBOT_QUIET_HOURS"
	EnvQuietUrgent      = "UBOT_QUIET_URGENT_WITHIN"
	EnvReminderTick     = "UBOT_REMINDER_INTERVAL"
	EnvSyncInterval     = "UBOT_SYNC_INTERVAL"
	EnvLogLevel         = "UBOT_LOG_LEVEL"
	EnvLogFormat        = "UBOT_LOG_FORMAT"
	EnvBroneICalURL     = "UBOT_BRONE_ICAL_URL"
)

// Config is the validated runtime configuration.
type Config struct {
	Discord       Discord
	DataDir       string
	Timezone      *time.Location
	EncryptionKey []byte
	Reminder      Reminder
	SyncInterval  time.Duration
	Log           Log
	// BroneICalURL is an optional fallback used when no `brone_ical_url`
	// secret is stored in the database.
	BroneICalURL string
}

// Discord holds chat platform settings.
type Discord struct {
	Token     string
	GuildID   string // optional: register commands for one guild (instant) instead of globally
	ChannelID string // the only channel the bot talks in
	OwnerID   string // optional: the only user allowed to use the bot
}

// Reminder holds reminder settings.
type Reminder struct {
	Offsets      []time.Duration
	Quiet        reminder.QuietHours
	UrgentWithin time.Duration
	TickInterval time.Duration
}

// Log holds logging settings.
type Log struct {
	Level slog.Level
	JSON  bool
}

// DBPath returns the location of the SQLite database file.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "ubot.db") }

// ReminderPolicy converts the settings to a reminder.Policy.
func (c Config) ReminderPolicy() reminder.Policy {
	return reminder.Policy{
		Offsets:      c.Reminder.Offsets,
		Quiet:        c.Reminder.Quiet,
		UrgentWithin: c.Reminder.UrgentWithin,
		Location:     c.Timezone,
	}
}

// NewLogger builds a slog.Logger writing to w.
func (l Log) NewLogger(w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: l.Level}
	if l.JSON {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// Load reads configuration through getenv (usually os.Getenv). All problems
// are reported together so the user can fix them in one go.
func Load(getenv func(string) string, mode Mode) (Config, error) {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	var c Config
	c.DataDir = get(EnvDataDir, "./data")
	c.BroneICalURL = get(EnvBroneICalURL, "")

	// Timezone.
	tz := get(EnvTimezone, "Asia/Jakarta")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		fail("%s: unknown timezone %q", EnvTimezone, tz)
		loc = time.UTC
	}
	c.Timezone = loc

	// Reminders.
	offsets, err := ParseOffsets(get(EnvReminderOffsets, "3d,1d,3h"))
	if err != nil {
		fail("%s: %v", EnvReminderOffsets, err)
	}
	c.Reminder.Offsets = offsets

	quiet, err := ParseQuietHours(get(EnvQuietHours, "23:00-06:00"))
	if err != nil {
		fail("%s: %v", EnvQuietHours, err)
	}
	c.Reminder.Quiet = quiet

	c.Reminder.UrgentWithin = parseDurationVar(get(EnvQuietUrgent, "2h"), EnvQuietUrgent, 0, 24*time.Hour, &errs)
	c.Reminder.TickInterval = parseDurationVar(get(EnvReminderTick, "1m"), EnvReminderTick, 10*time.Second, 10*time.Minute, &errs)
	c.SyncInterval = parseDurationVar(get(EnvSyncInterval, "20m"), EnvSyncInterval, 5*time.Minute, 24*time.Hour, &errs)

	// Logging.
	switch strings.ToLower(get(EnvLogLevel, "info")) {
	case "debug":
		c.Log.Level = slog.LevelDebug
	case "info":
		c.Log.Level = slog.LevelInfo
	case "warn", "warning":
		c.Log.Level = slog.LevelWarn
	case "error":
		c.Log.Level = slog.LevelError
	default:
		fail("%s: must be one of debug, info, warn, error", EnvLogLevel)
	}
	switch strings.ToLower(get(EnvLogFormat, "text")) {
	case "text":
	case "json":
		c.Log.JSON = true
	default:
		fail("%s: must be text or json", EnvLogFormat)
	}

	// Encryption key (needed by every mode that touches secrets).
	rawKey := get(EnvEncryptionKey, "")
	if rawKey == "" {
		fail("%s is required (generate one with `ubot keygen`)", EnvEncryptionKey)
	} else if key, err := DecodeKey(rawKey); err != nil {
		fail("%s: %v", EnvEncryptionKey, err)
	} else {
		c.EncryptionKey = key
	}

	// Discord.
	c.Discord = Discord{
		Token:     get(EnvDiscordToken, ""),
		GuildID:   get(EnvDiscordGuildID, ""),
		ChannelID: get(EnvDiscordChannelID, ""),
		OwnerID:   get(EnvDiscordOwnerID, ""),
	}
	for name, v := range map[string]string{
		EnvDiscordGuildID:   c.Discord.GuildID,
		EnvDiscordChannelID: c.Discord.ChannelID,
		EnvDiscordOwnerID:   c.Discord.OwnerID,
	} {
		if v != "" && !snowflake.MatchString(v) {
			fail("%s: must be a numeric Discord ID", name)
		}
	}
	if mode == ModeServe {
		if c.Discord.Token == "" {
			fail("%s is required", EnvDiscordToken)
		}
		if c.Discord.ChannelID == "" {
			fail("%s is required", EnvDiscordChannelID)
		}
	}

	return c, errors.Join(errs...)
}

var snowflake = regexp.MustCompile(`^\d{15,25}$`)

// DecodeKey decodes a base64 encoded 32 byte key.
func DecodeKey(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, errors.New("not valid base64")
	}
	if len(b) != 32 {
		return nil, fmt.Errorf("must decode to 32 bytes, got %d", len(b))
	}
	return b, nil
}

func parseDurationVar(s, name string, min, max time.Duration, errs *[]error) time.Duration {
	d, err := time.ParseDuration(s)
	switch {
	case err != nil:
		*errs = append(*errs, fmt.Errorf("%s: invalid duration %q", name, s))
	case d < min || d > max:
		*errs = append(*errs, fmt.Errorf("%s: must be between %s and %s", name, min, max))
	}
	return d
}

var offsetRe = regexp.MustCompile(`^(\d+)([dhm])$`)

// ParseOffsets parses a comma separated list such as "3d,1d,3h,30m".
// Units: d (days), h (hours), m (minutes). The result is sorted from the
// largest to the smallest offset and de-duplicated.
func ParseOffsets(s string) ([]time.Duration, error) {
	const maxOffset = 30 * 24 * time.Hour
	seen := map[time.Duration]bool{}
	var out []time.Duration
	for _, part := range strings.Split(s, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		m := offsetRe.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("invalid offset %q (use e.g. 3d, 1d, 3h, 30m)", part)
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid offset %q", part)
		}
		var d time.Duration
		switch m[2] {
		case "d":
			d = time.Duration(n) * 24 * time.Hour
		case "h":
			d = time.Duration(n) * time.Hour
		case "m":
			d = time.Duration(n) * time.Minute
		}
		if d > maxOffset {
			return nil, fmt.Errorf("offset %q exceeds 30 days", part)
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one offset is required")
	}
	for i := 1; i < len(out); i++ { // insertion sort, descending
		for j := i; j > 0 && out[j] > out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// ParseQuietHours parses "HH:MM-HH:MM" or "off".
func ParseQuietHours(s string) (reminder.QuietHours, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "off" || s == "none" || s == "" {
		return reminder.QuietHours{}, nil
	}
	from, to, ok := strings.Cut(s, "-")
	if !ok {
		return reminder.QuietHours{}, errors.New(`use "HH:MM-HH:MM" or "off"`)
	}
	start, err := parseClock(from)
	if err != nil {
		return reminder.QuietHours{}, err
	}
	end, err := parseClock(to)
	if err != nil {
		return reminder.QuietHours{}, err
	}
	return reminder.QuietHours{Enabled: start != end, Start: start, End: end}, nil
}

func parseClock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("invalid time %q (use HH:MM)", s)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}
