package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"heed/internal/reminder"
)

type Mode int

const (
	ModeServe Mode = iota
	ModeCLI
)

const (
	EnvDiscordToken     = "HEED_DISCORD_TOKEN"
	EnvDiscordGuildID   = "HEED_DISCORD_GUILD_ID"
	EnvDiscordChannelID = "HEED_DISCORD_CHANNEL_ID"
	EnvDiscordOwnerID   = "HEED_DISCORD_OWNER_ID"
	EnvEncryptionKey    = "HEED_ENCRYPTION_KEY"
	EnvDataDir          = "HEED_DATA_DIR"
	EnvTimezone         = "HEED_TIMEZONE"
	EnvReminderOffsets  = "HEED_REMINDER_OFFSETS"
	EnvQuietHours       = "HEED_QUIET_HOURS"
	EnvQuietUrgent      = "HEED_QUIET_URGENT_WITHIN"
	EnvReminderTick     = "HEED_REMINDER_INTERVAL"
	EnvSyncInterval     = "HEED_SYNC_INTERVAL"
	EnvLogLevel         = "HEED_LOG_LEVEL"
	EnvLogFormat        = "HEED_LOG_FORMAT"
	EnvBroneICalURL     = "HEED_BRONE_ICAL_URL"
	EnvFailureNotify    = "HEED_FAILURE_NOTIFY_AFTER"
	EnvBriefTime        = "HEED_BRIEF_TIME"
	EnvKeyFile          = "HEED_KEY_FILE"
	EnvBroneBaseURL     = "HEED_BRONE_BASE_URL"
)

type Config struct {
	Discord       Discord
	DataDir       string
	Timezone      *time.Location
	EncryptionKey []byte
	KeyFile       string
	Reminder      Reminder
	SyncInterval  time.Duration
	NotifyAfter   int
	Brief         Brief
	Log           Log
	BroneICalURL  string
	BroneBaseURL  string
}

type Brief struct {
	Enabled bool
	At      time.Duration
}

type Discord struct {
	Token     string
	GuildID   string
	ChannelID string
	OwnerID   string
}

type Reminder struct {
	Offsets      []time.Duration
	Quiet        reminder.QuietHours
	UrgentWithin time.Duration
	TickInterval time.Duration
}

type Log struct {
	Level slog.Level
	JSON  bool
}

func (c Config) DBPath() string { return filepath.Join(c.DataDir, "heed.db") }

func (l Log) NewLogger(w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: l.Level}
	if l.JSON {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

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
	c.BroneBaseURL = get(EnvBroneBaseURL, "https://brone.ub.ac.id")
	if u, err := url.Parse(c.BroneBaseURL); err != nil || u.Scheme != "https" || u.Host == "" {
		fail("%s: must be an https URL", EnvBroneBaseURL)
	}

	tz := get(EnvTimezone, "Asia/Jakarta")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		fail("%s: unknown timezone %q", EnvTimezone, tz)
		loc = time.UTC
	}
	c.Timezone = loc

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
	c.NotifyAfter = parseIntVar(get(EnvFailureNotify, "3"), EnvFailureNotify, 1, 100, &errs)
	if at, on, err := ParseBriefTime(get(EnvBriefTime, "06:30")); err != nil {
		fail("%s: %v", EnvBriefTime, err)
	} else {
		c.Brief = Brief{Enabled: on, At: at}
	}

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

	if rawKey := get(EnvEncryptionKey, ""); rawKey != "" {
		if key, err := DecodeKey(rawKey); err != nil {
			fail("%s: %v", EnvEncryptionKey, err)
		} else {
			c.EncryptionKey = key
		}
	}
	c.KeyFile = get(EnvKeyFile, filepath.Join(c.DataDir, "..", "keys", "heed.key"))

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
	if mode == ModeServe && c.Discord.Token == "" {
		fail("%s is required", EnvDiscordToken)
	}
	if (c.Discord.ChannelID == "") != (c.Discord.OwnerID == "") {
		fail("%s and %s must be set together, or both left empty to use /setup", EnvDiscordChannelID, EnvDiscordOwnerID)
	}

	return c, errors.Join(errs...)
}

var snowflake = regexp.MustCompile(`^\d{15,25}$`)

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

func parseDurationVar(s, name string, lo, hi time.Duration, errs *[]error) time.Duration {
	d, err := time.ParseDuration(s)
	switch {
	case err != nil:
		*errs = append(*errs, fmt.Errorf("%s: invalid duration %q", name, s))
	case d < lo || d > hi:
		*errs = append(*errs, fmt.Errorf("%s: must be between %s and %s", name, lo, hi))
	}
	return d
}

var offsetRe = regexp.MustCompile(`^(\d+)([dhm])$`)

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
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] > out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func ParseQuietHours(s string) (reminder.QuietHours, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "off" || s == "none" || s == "" {
		return reminder.QuietHours{}, nil
	}
	from, to, ok := strings.Cut(s, "-")
	if !ok {
		return reminder.QuietHours{}, errors.New(`use "HH:MM-HH:MM" or "off"`)
	}
	start, err := ParseClock(from)
	if err != nil {
		return reminder.QuietHours{}, err
	}
	end, err := ParseClock(to)
	if err != nil {
		return reminder.QuietHours{}, err
	}
	return reminder.QuietHours{Enabled: start != end, Start: start, End: end}, nil
}

func ParseClock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("invalid time %q (use HH:MM)", s)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

func parseIntVar(s, name string, lo, hi int, errs *[]error) int {
	n, err := strconv.Atoi(s)
	switch {
	case err != nil:
		*errs = append(*errs, fmt.Errorf("%s: invalid number %q", name, s))
	case n < lo || n > hi:
		*errs = append(*errs, fmt.Errorf("%s: must be between %d and %d", name, lo, hi))
	}
	return n
}

func ParseBriefTime(s string) (at time.Duration, enabled bool, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "off" || s == "none" {
		return 0, false, nil
	}
	at, err = ParseClock(s)
	return at, err == nil, err
}

func FormatOffsets(offsets []time.Duration) string {
	parts := make([]string, len(offsets))
	for i, d := range offsets {
		switch {
		case d%(24*time.Hour) == 0:
			parts[i] = strconv.Itoa(int(d/(24*time.Hour))) + "d"
		case d%time.Hour == 0:
			parts[i] = strconv.Itoa(int(d/time.Hour)) + "h"
		default:
			parts[i] = strconv.Itoa(int(d/time.Minute)) + "m"
		}
	}
	return strings.Join(parts, ",")
}

func FormatClock(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

func FormatQuietHours(q reminder.QuietHours) string {
	if !q.Enabled {
		return "off"
	}
	return FormatClock(q.Start) + "-" + FormatClock(q.End)
}
